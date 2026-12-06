package auth

import (
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/rpicx-open/backend/internal/security"
)

// argon2ParamSegment 取 PHC 串里的参数段（m=…,t=…,p=…），用于断言两次校验成本等价。
func argon2ParamSegment(hash string) string {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 {
		return ""
	}
	return parts[1] + "/" + parts[2] + "/" + parts[3]
}

func medianDuration(runs int, fn func()) time.Duration {
	samples := make([]time.Duration, 0, runs)
	for i := 0; i < runs; i++ {
		start := time.Now()
		fn()
		samples = append(samples, time.Since(start))
	}
	sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
	return samples[len(samples)/2]
}

// S-45① 回归：登录时「账号不存在」分支必须付出与「密码错误」一样的 Argon2id 代价。
// 原实现查到用户不存在就直接返回，响应时间比密码错误短一个数量级，
// 登录接口因此成了邮箱枚举器（注册路径当时已刻意做成对称耗时）。
func TestLoginWithUnknownEmailPaysPasswordVerifyCost(t *testing.T) {
	store := newMemoryStore()
	service := newTestService(t, store, Config{AccessTTL: time.Minute, RefreshTTL: time.Hour, Argon2: testArgon2Params()})
	registered, _, err := service.RegisterWithMetadata("victim@example.com", "S3cret-pass!", "受害者", SessionMetadata{})
	if err != nil {
		t.Fatal(err)
	}

	missErr := func() {
		if _, _, err := service.Login("nobody@example.com", "S3cret-pass!"); err == nil {
			t.Error("unknown email must still fail")
		}
	}
	hitErr := func() {
		if _, _, err := service.Login(registered.Email, "wrong-password"); err == nil {
			t.Error("wrong password must still fail")
		}
	}

	// 等成本的结构定义：dummy 哈希必须是 argon2id，且参数段与库里真实账号完全一致。
	service.equalizeCredentialCheck("anything")
	if !strings.HasPrefix(service.dummyHash, "$argon2id$") {
		t.Fatalf("账号不存在分支没有可用的等成本哈希: %q", service.dummyHash)
	}
	if got, want := argon2ParamSegment(service.dummyHash), argon2ParamSegment(registered.PasswordHash); got != want {
		t.Fatalf("等成本哈希参数与真实账号不一致: got %s want %s", got, want)
	}
	if _, err := security.VerifyPassword(service.dummyHash, "rpicx-spec09-timing-equalizer"); err != nil {
		t.Fatalf("等成本哈希必须可被正常校验: %v", err)
	}

	// 预热 sync.Once 的一次性建哈希开销，再比中位耗时。
	missErr()
	miss := medianDuration(7, missErr)
	hit := medianDuration(7, hitErr)
	// 修复前 miss ≈ 一次 map 查找（微秒级），hit ≈ 一次 Argon2id 校验（毫秒级），比值远小于 0.1。
	if miss*10 < hit {
		t.Fatalf("未知邮箱的耗时（%s）仍远低于密码错误（%s），登录接口还在泄露账号是否存在", miss, hit)
	}
}

// 修复只增加耗时，不得改变任何判定结果：正确口令仍登录成功，封禁账号仍返回 ErrBanned。
func TestLoginTimingEqualizationKeepsSemantics(t *testing.T) {
	store := newMemoryStore()
	service := newTestService(t, store, Config{AccessTTL: time.Minute, RefreshTTL: time.Hour, Argon2: testArgon2Params()})
	user, _, err := service.RegisterWithMetadata("ok@example.com", "S3cret-pass!", "正常", SessionMetadata{})
	if err != nil {
		t.Fatal(err)
	}
	if _, pair, err := service.Login("ok@example.com", "S3cret-pass!"); err != nil || pair.AccessToken == "" {
		t.Fatalf("正确口令必须仍然登录成功: err=%v pair=%+v", err, pair)
	}
	bannedAt := time.Now()
	stored, err := store.FindUserByEmail(user.Email)
	if err != nil {
		t.Fatal(err)
	}
	stored.BannedAt = &bannedAt
	if _, _, err := service.Login(user.Email, "S3cret-pass!"); err != ErrBanned {
		t.Fatalf("封禁账号仍应返回 ErrBanned，实际 %v", err)
	}
	stored.BannedAt = nil
	if _, _, err := service.Login("ghost@example.com", "whatever"); err != ErrInvalidCredentials {
		t.Fatalf("未知邮箱必须返回 ErrInvalidCredentials（不得区分「邮箱不存在」），实际 %v", err)
	}
}
