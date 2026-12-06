package oauth

import "context"

type Status struct {
	GitHub bool `json:"github"`
	Google bool `json:"google"`
	WeChat bool `json:"wechat"`
	QQ     bool `json:"qq"`
}
type StatusProvider interface {
	Status(context.Context) (Status, error)
}
