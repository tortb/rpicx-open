package security

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"sync"
)

// EnvTrustedProxyCIDRS 是可信代理段的环境变量名（逗号分隔 CIDR）。
const EnvTrustedProxyCIDRS = "TRUSTED_PROXY_CIDRS"

// UnknownIP 是「来源未知」在 inet 列里的占位值：PostgreSQL 的 inet 不接受空串，
// 写入空串会让整条 INSERT 失败（历史实现因此统一落到 0.0.0.0）。
const UnknownIP = "0.0.0.0"

// 转发头采信来源标记（诊断接口据此说明这次是凭什么定的客户端 IP）。
const (
	IPSourceRemoteAddr = "remote_addr"
	IPSourceXRealIP    = "x-real-ip"
	IPSourceXFF        = "x-forwarded-for"
)

// builtinTrustedProxyCIDRs 是「未配置 TRUSTED_PROXY_CIDRS」时的默认可信代理段：
// 回环 + RFC1918 + IPv6 回环/ULA，等价于本模块改造前的硬编码判定
// （netip 的 loopback 段是 127.0.0.0/8 与 ::1，private 段是 10/8、172.16/12、
// 192.168/16 与 fc00::/7），因此同机 OpenResty 反代与 VPC 内网反代都不必改配置。
//
// 刻意不含链路本地段（169.254.0.0/16、fe80::/10）：能以对端链路本地地址直连 API 的
// 只有同一 L2 广播域内的机器，把它当可信代理等于让同段任意主机伪造 X-Real-IP，
// 从而污染限流键、登录锁定与审计里的来源 IP。
//
// 前置 CDN 时必须把 CDN 网段追加进来（TRUSTED_PROXY_CIDRS=203.0.113.0/24,...），
// 否则解析结果是 CDN 节点 IP 而不是真实客户端。
var builtinTrustedProxyCIDRs = []string{
	"127.0.0.0/8",
	"::1/128",
	"10.0.0.0/8",
	"172.16.0.0/12",
	"192.168.0.0/16",
	"fc00::/7",
}

// 配置里的两个语义标记（大小写不敏感）：
//   - "default"：显式带上内置默认可信段（与不写等价）
//   - "none"：丢掉内置默认可信段，只用配置里显式列出的段（把 API 暴露在同段内网、
//     不想让任意内网机器信头时才需要）
const (
	tokenBuiltinProxies = "default"
	tokenNoBuiltin      = "none"
)

// ClientIPResolver 按「可信代理集合」解析客户端真实 IP。零值不可用，
// 请用 NewClientIPResolver / ConfigureTrustedProxyCIDRs 构造；构造结果只读，可并发共享。
type ClientIPResolver struct {
	includeBuiltIn bool
	builtInNets    []netip.Prefix
	configuredNets []netip.Prefix
	configured     []string // 配置里追加的段（已归一化为 CIDR），诊断用
	raw            string
	configErr      error
}

// NewClientIPResolver 解析逗号分隔的可信代理 CIDR 列表。
//
//   - raw 为空 → 只用内置默认可信段（回环 + RFC1918/ULA），与既有部署形态兼容。
//   - raw 里的网段是**追加**到内置默认段之上（同机 OpenResty 场景不能丢回环段）；
//     需要只信显式列出的段时加一个 "none" 条目。
//   - 非法条目（无法解析、0.0.0.0/0 与 ::/0 这种「信任全世界」的整段）会让本次构造
//     **回退为仅内置默认段**并返回 error。返回的 resolver 始终可用：
//     配置写错不该让 API 起不来，更不该把信任面放大。
func NewClientIPResolver(raw string) (*ClientIPResolver, error) {
	res := &ClientIPResolver{raw: strings.TrimSpace(raw)}
	entries := splitProxyEntries(res.raw)
	res.includeBuiltIn = true
	for _, entry := range entries {
		if strings.EqualFold(entry, tokenNoBuiltin) {
			res.includeBuiltIn = false
		}
		if strings.EqualFold(entry, tokenBuiltinProxies) {
			res.includeBuiltIn = true
		}
	}
	if res.includeBuiltIn {
		res.builtInNets = mustBuiltinPrefixes()
	}
	for _, entry := range entries {
		if strings.EqualFold(entry, tokenNoBuiltin) || strings.EqualFold(entry, tokenBuiltinProxies) {
			continue
		}
		prefix, err := parseTrustedProxyPrefix(entry)
		if err != nil {
			res.configErr = fmt.Errorf("%s 含无效条目 %q: %w（已回退为仅内置默认可信段）", EnvTrustedProxyCIDRS, entry, err)
			return &ClientIPResolver{includeBuiltIn: true, builtInNets: mustBuiltinPrefixes(), raw: res.raw, configErr: res.configErr}, res.configErr
		}
		res.configured = append(res.configured, prefix.String())
		res.configuredNets = append(res.configuredNets, prefix)
	}
	return res, nil
}

func splitProxyEntries(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	entries := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			entries = append(entries, p)
		}
	}
	return entries
}

// parseTrustedProxyPrefix 接受裸 IP 与 CIDR，返回掩码后的前缀。
// 整段地址（0.0.0.0/0、::/0）一律拒绝：那等于「任何直连者都能伪造转发头」。
func parseTrustedProxyPrefix(raw string) (netip.Prefix, error) {
	cidr, err := NormalizeCIDR(raw)
	if err != nil {
		return netip.Prefix{}, err
	}
	prefix, err := netip.ParsePrefix(cidr)
	if err != nil {
		return netip.Prefix{}, err
	}
	// 先归一化再判整段：::ffff:0:0/96 折叠后就是 0.0.0.0/0，不能被当成「有效配置」。
	prefix = normalizePrefix(prefix)
	if prefix.Bits() == 0 {
		return netip.Prefix{}, errors.New("可信代理不能是整段地址，否则任何来源都能伪造转发头")
	}
	return prefix, nil
}

// normalizePrefix 把 4-in-6 形式的前缀折成 IPv4 前缀，避免 ::ffff:10.0.0.0/104 这类
// 等价写法在比较时漏配。
func normalizePrefix(prefix netip.Prefix) netip.Prefix {
	addr := prefix.Addr()
	if unmapped := addr.Unmap(); unmapped != addr {
		bits := prefix.Bits()
		if unmapped.Is4() && bits >= 96 {
			bits -= 96
		}
		if !netip.PrefixFrom(unmapped, bits).IsValid() {
			return prefix
		}
		return netip.PrefixFrom(unmapped, bits).Masked()
	}
	return prefix.Masked()
}

func mustBuiltinPrefixes() []netip.Prefix {
	nets := make([]netip.Prefix, 0, len(builtinTrustedProxyCIDRs))
	for _, cidr := range builtinTrustedProxyCIDRs {
		nets = append(nets, netip.MustParsePrefix(cidr))
	}
	return nets
}

// IsTrusted 判断给定地址是否属于可信代理集合（入参可以是带端口/方括号的原始值）。
func (res *ClientIPResolver) IsTrusted(raw string) bool {
	addr := NormalizeIP(raw)
	if addr == "" {
		return false
	}
	parsed, err := netip.ParseAddr(addr)
	if err != nil {
		return false
	}
	parsed = parsed.Unmap()
	// 入参先 Unmap（::ffff:127.0.0.1 与 127.0.0.1 等价），配置段在
	// parseTrustedProxyPrefix 里也已折叠成同族前缀，因此一次比较即可覆盖。
	return res.matches(parsed)
}

func (res *ClientIPResolver) matches(addr netip.Addr) bool {
	if res == nil {
		return false
	}
	for _, prefix := range res.builtInNets {
		if prefix.Contains(addr) {
			return true
		}
	}
	for _, prefix := range res.configuredNets {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

// TrustedProxyCIDRs 返回当前生效的可信代理段（内置默认段展开 + 配置追加的段），诊断接口用。
func (res *ClientIPResolver) TrustedProxyCIDRs() []string {
	out := make([]string, 0, len(res.builtInNets)+len(res.configuredNets))
	if res.includeBuiltIn {
		out = append(out, builtinTrustedProxyCIDRs...)
	}
	out = append(out, res.configured...)
	return out
}

// BuiltinTrustedProxyCIDRs 返回未配置时生效的内置默认可信段（诊断接口用来对比差异）。
func BuiltinTrustedProxyCIDRs() []string {
	out := make([]string, len(builtinTrustedProxyCIDRs))
	copy(out, builtinTrustedProxyCIDRs)
	return out
}

// IsLoopbackIP 判断地址是回环地址（同机部署形态的判据，诊断接口用）。
func IsLoopbackIP(raw string) bool {
	ip := NormalizeIP(raw)
	if ip == "" {
		return false
	}
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	return addr.Unmap().IsLoopback()
}

// TrustedProxyConfig 返回配置的原始值（空串表示未配置、走内置默认段）。
func (res *ClientIPResolver) TrustedProxyConfig() string { return res.raw }

// TrustsBuiltinProxies 报告当前集合是否仍包含内置默认可信段（配置里写了 "none" 时为 false）。
func (res *ClientIPResolver) TrustsBuiltinProxies() bool { return res.includeBuiltIn }

// ConfigError 返回上一次装配里的配置错误（nil 表示配置可用或没有配置）。
func (res *ClientIPResolver) ConfigError() error { return res.configErr }

// ClientIPInfo 是一次解析的完整痕迹，供管理员诊断接口原样回显。
// 只包含来源相关的头，绝不涉及 Cookie / Authorization 等凭证类头。
type ClientIPInfo struct {
	ClientIP      string   `json:"client_ip"`       // 最终采信的真实客户端 IP
	Source        string   `json:"source"`          // 采信依据：remote_addr / x-real-ip / x-forwarded-for
	PeerIP        string   `json:"peer_ip"`         // RemoteAddr 规范化后的对端地址
	PeerTrusted   bool     `json:"peer_trusted"`    // 对端是否属于可信代理集合
	RemoteAddr    string   `json:"remote_addr"`     // 原值
	XRealIP       string   `json:"x_real_ip"`       // 原值
	XForwardedFor []string `json:"x_forwarded_for"` // 每个 XFF 头的原值（多个头 = 可疑信号）
	Warnings      []string `json:"warnings,omitempty"`
}

// ClientIP 解析真实客户端 IP，用于限流键、会话/审计记录等安全敏感场景。
//
// 信任模型（与负责人签字的规则一致）：
//  1. 只有直连对端（RemoteAddr）落在可信代理集合里时，才采纳任何转发头；
//     否则一律用对端地址，客户端自造的 X-Forwarded-For/X-Real-IP 直接失效。
//  2. 对端可信时优先采信 X-Real-IP（由边缘 nginx 用 $remote_addr 覆盖写入，
//     客户端无法伪造）；若它的值本身就是可信代理地址（说明边缘没启用 real_ip 改写），
//     则继续按 X-Forwarded-For 逐跳剥离，避免来源被记成代理自己。
//  3. X-Forwarded-For **从右向左**逐跳剥离：跳过所有属于可信代理的跳，取第一个非可信地址。
//     绝不取第一个值 —— 首项是客户端可任意伪造的。
//  4. 以上都拿不到合法值时回退 RemoteAddr（而不是 0.0.0.0），非法值一律跳过。
//
// 所有候选值都要经过 IPv6 规范化（去 zone id、方括号、端口，统一为压缩小写形式）。
func (res *ClientIPResolver) ClientIP(r *http.Request) string {
	return res.Trace(r).ClientIP
}

// Trace 给出解析过程的全部依据，供诊断接口使用；行为与 ClientIP 完全一致。
func (res *ClientIPResolver) Trace(r *http.Request) ClientIPInfo {
	info := ClientIPInfo{Source: IPSourceRemoteAddr}
	if r == nil {
		info.Source = ""
		return info
	}
	info.RemoteAddr = r.RemoteAddr
	info.XRealIP = r.Header.Get("X-Real-IP")
	info.XForwardedFor = r.Header.Values("X-Forwarded-For")

	info.PeerIP = normalizeCandidateIP(r.RemoteAddr)
	if info.PeerIP == "" {
		// 连对端都不是合法 IP（unix socket、测试构造的空 RemoteAddr 等）：
		// 没有任何可采信的依据，返回空串由调用方决定占位值。
		info.Source = ""
		return info
	}
	info.ClientIP = info.PeerIP
	info.PeerTrusted = res.IsTrusted(info.PeerIP)
	if !info.PeerTrusted {
		if note := noteIfForwardedHeaders(info); note != "" {
			info.Warnings = append(info.Warnings, note)
		}
		return info
	}
	// 逐跳剥离的候选链：多个 X-Forwarded-For 头按出现顺序拼接（Go 的 Get 也是这么合并的），
	// 但头数>1 本身就是伪造/中间层配置异常的信号，无论最终采信什么都要写进告警。
	var hops []string
	for _, header := range info.XForwardedFor {
		hops = append(hops, strings.Split(header, ",")...)
	}
	if len(info.XForwardedFor) > 1 {
		info.Warnings = append(info.Warnings, "X-Forwarded-For 出现了多个头（"+fmt.Sprint(len(info.XForwardedFor))+" 个），多层代理配置异常时才可出现，请按原值核对")
	}
	if real := normalizeCandidateIP(info.XRealIP); real != "" && !res.IsTrusted(real) {
		info.ClientIP, info.Source = real, IPSourceXRealIP
		return info
	}
	for i := len(hops) - 1; i >= 0; i-- {
		ip := normalizeCandidateIP(hops[i])
		if ip == "" || res.IsTrusted(ip) {
			continue
		}
		info.ClientIP, info.Source = ip, IPSourceXFF
		return info
	}
	// 走到这里说明转发头里没有任何「非可信代理」的地址：结果仍是代理自身。
	if res.IsTrusted(info.ClientIP) {
		info.Warnings = append(info.Warnings,
			"解析结果 "+info.ClientIP+" 仍落在可信代理段内，通常是边缘未启用 real_ip 改写，或前置 CDN 网段未配进 "+EnvTrustedProxyCIDRS)
	}
	return info
}

// noteIfForwardedHeaders 对端不可信却带着转发头时给一句解释（诊断用）。
func noteIfForwardedHeaders(info ClientIPInfo) string {
	if strings.TrimSpace(info.XRealIP) == "" && len(info.XForwardedFor) == 0 {
		return ""
	}
	return fmt.Sprintf("对端 %s 不在可信代理集合内，转发头已忽略（若它其实是可信代理，请把它加进 %s）", info.PeerIP, EnvTrustedProxyCIDRS)
}

// ---- 包级默认解析器（保留「无配置即默认」入口，调用点不必全部改签名） ----------------

var (
	defaultIPMu       sync.RWMutex
	defaultIPResolver *ClientIPResolver
)

// DefaultClientIPResolver 返回包级默认解析器：首次使用时按 TRUSTED_PROXY_CIDRS 惰性装配，
// 因此即使装配代码没显式调用 ConfigureTrustedProxyCIDRs，配置项也照样生效。
func DefaultClientIPResolver() *ClientIPResolver {
	defaultIPMu.RLock()
	res := defaultIPResolver
	defaultIPMu.RUnlock()
	if res != nil {
		return res
	}
	defaultIPMu.Lock()
	defer defaultIPMu.Unlock()
	if defaultIPResolver == nil {
		// 忽略 error：NewClientIPResolver 出错时返回的是「仅内置默认段」的安全解析器，
		// 错误本身通过 ConfigError() 供诊断接口显示。
		defaultIPResolver, _ = NewClientIPResolver(os.Getenv(EnvTrustedProxyCIDRS))
	}
	return defaultIPResolver
}

// ConfigureTrustedProxyCIDRs 是统一装配入口（main.go 启动时调一次即可）：
// 设置包级默认解析器后，所有 security.ClientIP(r) 调用点（限速键、注册/登录来源 IP、
// 审计、访问日志）自动按同一份可信代理集合解析，无需逐个改函数签名。
//
// 返回值只用于日志：raw 里有非法条目时默认解析器会退到内置默认段（fail-safe）。
func ConfigureTrustedProxyCIDRs(raw string) error {
	res, err := NewClientIPResolver(raw)
	defaultIPMu.Lock()
	defaultIPResolver = res
	defaultIPMu.Unlock()
	return err
}

// ConfigureTrustedProxyCIDRsFromEnv 读取 TRUSTED_PROXY_CIDRS 后调用 ConfigureTrustedProxyCIDRs。
func ConfigureTrustedProxyCIDRsFromEnv() error {
	return ConfigureTrustedProxyCIDRs(os.Getenv(EnvTrustedProxyCIDRS))
}

// ClientIP 用包级默认解析器解析客户端真实 IP（既有调用点保持原签名）。
func ClientIP(r *http.Request) string { return DefaultClientIPResolver().ClientIP(r) }

// TraceClientIP 用包级默认解析器给出完整解析依据。
func TraceClientIP(r *http.Request) ClientIPInfo { return DefaultClientIPResolver().Trace(r) }

// ---- IP 清洗工具（全仓库唯一实现） --------------------------------------------------

// NormalizeIP 把候选值清洗成规范 IP：去首尾空白与引号、去端口、去 IPv6 方括号、
// 去 IPv4-mapped 前缀，输出 netip 的压缩小写形式；**含 zone id（fe80::1%eth0）或任何
// 非法文本时返回空串** —— 适合写 inet 列与做限速键的场合（inet 写入非法值会拖垮整批插入）。
func NormalizeIP(raw string) string {
	v := addressToken(raw)
	if v == "" || strings.ContainsRune(v, '%') {
		return ""
	}
	addr, err := netip.ParseAddr(v)
	if err != nil {
		return ""
	}
	return addr.Unmap().String()
}

// normalizeCandidateIP 与 NormalizeIP 同规则，但先剥离 IPv6 zone id
// （链路本地地址带 zone 时 zone 只是本机网卡标识，不属于地址本身，也不该进限流键）。
func normalizeCandidateIP(raw string) string {
	v := addressToken(raw)
	if i := strings.IndexByte(v, '%'); i >= 0 {
		v = v[:i]
	}
	return NormalizeIP(v)
}

// addressToken 去掉端口与方括号/引号，返回裸地址文本（不做合法性判定）。
func addressToken(raw string) string {
	v := strings.Trim(strings.TrimSpace(raw), `"'`)
	if v == "" {
		return ""
	}
	// "1.2.3.4:5678"、"[2001:db8::1]:443"、"[fe80::1%eth0]:443" 都能被 SplitHostPort 拆出主机段；
	// 裸 IPv6（2001:db8::1）会因 "too many colons" 报错，此时原样返回。
	if host, _, err := net.SplitHostPort(v); err == nil {
		v = strings.TrimSpace(host)
	}
	return strings.Trim(v, "[]")
}

// NormalizeIPForStore 给出可安全写入 inet 列的值：非法或空一律回退 UnknownIP（0.0.0.0），
// 绝不返回空串（PostgreSQL inet 不接受空字符串，会让整条 INSERT 失败）。
func NormalizeIPForStore(raw string) string {
	if ip := NormalizeIP(raw); ip != "" {
		return ip
	}
	return UnknownIP
}

// NormalizeCIDR 接受裸 IP 或 CIDR，统一规范化为 CIDR（裸 IP 补 /32 或 /128，
// 主机位非零的 CIDR 归一化成网络地址——否则按前缀匹配时会漏掉整段）。
func NormalizeCIDR(raw string) (string, error) {
	v := strings.Trim(strings.TrimSpace(raw), `"'`)
	if v == "" {
		return "", errors.New("ip_cidr 不能为空")
	}
	if !strings.Contains(v, "/") {
		if strings.ContainsRune(v, '%') {
			return "", errors.New("ip_cidr 不是合法的 IP 或 CIDR")
		}
		addr, err := netip.ParseAddr(v)
		if err != nil {
			return "", errors.New("ip_cidr 不是合法的 IP 或 CIDR")
		}
		addr = addr.Unmap()
		if addr.Is4() {
			return addr.String() + "/32", nil
		}
		return addr.String() + "/128", nil
	}
	prefix, err := netip.ParsePrefix(v)
	if err != nil || !prefix.IsValid() {
		return "", errors.New("ip_cidr 不是合法的 IP 或 CIDR")
	}
	return normalizePrefix(prefix).String(), nil
}
