package sms

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

type Provider interface { SendCode(context.Context, string, string) error }
type Config struct { Provider string `json:"provider"`; Region string `json:"region"`; SignName string `json:"sign_name"`; TemplateID string `json:"template_id"`; TemplateParams map[string]string `json:"template_params"` }
type Credentials struct { AccessKeyID string `json:"access_key_id"`; AccessKeySecret string `json:"access_key_secret"`; AppID string `json:"app_id"`; SecretID string `json:"secret_id"`; SecretKey string `json:"secret_key"` }
type Client struct { Config Config; Credentials Credentials; HTTP *http.Client }
func (c *Client) SendCode(ctx context.Context, phone, code string) error {
 if c==nil || strings.TrimSpace(c.Config.SignName)=="" || strings.TrimSpace(c.Config.TemplateID)=="" { return errors.New("SMS sign and template are required") }
 vals:=map[string]string{}; for k,v:=range c.Config.TemplateParams { vals[k]=strings.ReplaceAll(v,"{{code}}",code) }; if len(vals)==0 { vals["code"]=code }
 client:=c.HTTP; if client==nil { client=&http.Client{Timeout:10*time.Second} }
 var req *http.Request; var err error
 switch strings.ToLower(c.Config.Provider) {
 case "aliyun":
  if c.Credentials.AccessKeyID=="" || c.Credentials.AccessKeySecret=="" { return errors.New("Aliyun SMS credentials are required") }
  args:=map[string]string{"AccessKeyId":c.Credentials.AccessKeyID,"Action":"SendSms","Format":"JSON","PhoneNumbers":phone,"SignName":c.Config.SignName,"SignatureMethod":"HMAC-SHA1","SignatureNonce":fmt.Sprint(time.Now().UnixNano()),"SignatureVersion":"1.0","TemplateCode":c.Config.TemplateID,"TemplateParam":mustJSON(vals),"Timestamp":time.Now().UTC().Format("2006-01-02T15:04:05Z"),"Version":"2017-05-25"}
  keys:=make([]string,0,len(args)); for k:=range args {keys=append(keys,k)}; sort.Strings(keys); var canonical strings.Builder; for i,k:=range keys {if i>0 {canonical.WriteByte('&')}; canonical.WriteString(escape(k)+"="+escape(args[k]))}
  signText:="GET&%2F&"+escape(canonical.String()); mac:=hmac.New(sha1.New,[]byte(c.Credentials.AccessKeySecret+"&")); mac.Write([]byte(signText)); args["Signature"]=base64.StdEncoding.EncodeToString(mac.Sum(nil)); form:=url.Values{}; for k,v:=range args {form.Set(k,v)}; req,err=http.NewRequestWithContext(ctx,"POST","https://dysmsapi.aliyuncs.com/",strings.NewReader(form.Encode())); if err==nil {req.Header.Set("Content-Type","application/x-www-form-urlencoded")}
 case "tencent":
  if c.Credentials.SecretID=="" || c.Credentials.SecretKey=="" || c.Credentials.AppID=="" || c.Config.Region=="" {return errors.New("Tencent SMS credentials and region are required")}
  params:=make([]string,0,len(vals)); for _,k:=range sortedKeys(vals){params=append(params,vals[k])}; payload:=map[string]any{"PhoneNumberSet":[]string{phone},"SmsSdkAppId":c.Credentials.AppID,"SignName":c.Config.SignName,"TemplateId":c.Config.TemplateID,"TemplateParamSet":params}; raw,_:=json.Marshal(payload); stamp:=time.Now().UTC().Unix(); date:=time.Unix(stamp,0).UTC().Format("2006-01-02"); host:="sms.tencentcloudapi.com"; canonical:="content-type:application/json; charset=utf-8\nhost:"+host+"\nx-tc-action:sendsms\n\ncontent-type;host;x-tc-action\n"+hash256(raw); toSign:=fmt.Sprintf("TC3-HMAC-SHA256\n%d\n%s/sms/tc3_request\n%s",stamp,date,hash256([]byte(canonical))); sd:=hmacSum([]byte("TC3"+c.Credentials.SecretKey),[]byte(date),sha256.New); ss:=hmacSum(sd,[]byte("sms"),sha256.New); sk:=hmacSum(ss,[]byte("tc3_request"),sha256.New); sig:=hex.EncodeToString(hmacSum(sk,[]byte(toSign),sha256.New)); authz:=fmt.Sprintf("TC3-HMAC-SHA256 Credential=%s/%s/sms/tc3_request, SignedHeaders=content-type;host;x-tc-action, Signature=%s",c.Credentials.SecretID,date,sig); req,err=http.NewRequestWithContext(ctx,"POST","https://"+host,bytes.NewReader(raw)); if err==nil {req.Header.Set("Authorization",authz); req.Header.Set("Content-Type","application/json; charset=utf-8"); req.Header.Set("X-TC-Action","SendSms"); req.Header.Set("X-TC-Version","2021-01-11"); req.Header.Set("X-TC-Region",c.Config.Region); req.Header.Set("X-TC-Timestamp",fmt.Sprint(stamp))}
 default: return errors.New("unsupported SMS provider")
 }
 if err!=nil{return err}; resp,err:=client.Do(req); if err!=nil{return err}; defer resp.Body.Close(); data,_:=io.ReadAll(io.LimitReader(resp.Body,1<<20)); if resp.StatusCode<200||resp.StatusCode>=300{return fmt.Errorf("SMS provider returned HTTP %d",resp.StatusCode)}; var result map[string]any; if json.Unmarshal(data,&result)!=nil{return errors.New("invalid SMS provider response")}; encoded,_:=json.Marshal(result); if bytes.Contains(encoded,[]byte(`"Error"`)) || (strings.EqualFold(c.Config.Provider,"aliyun") && !bytes.Contains(encoded,[]byte(`"Code":"OK"`))) {return errors.New("SMS provider rejected request")}; return nil
}
func mustJSON(v any) string {b,_:=json.Marshal(v); return string(b)}
func sortedKeys(m map[string]string) []string {k:=make([]string,0,len(m)); for x:=range m{k=append(k,x)}; sort.Strings(k); return k}
func escape(v string) string {return strings.ReplaceAll(url.QueryEscape(v),"+","%20")}
func hash256(v []byte) string {h:=sha256.Sum256(v); return hex.EncodeToString(h[:])}
func hmacSum(key,data []byte,newHash func() hash.Hash) []byte {m:=hmac.New(newHash,key); m.Write(data); return m.Sum(nil)}
type Unavailable struct{}
func (Unavailable) SendCode(context.Context,string,string) error {return errors.New("SMS provider is not configured")}
