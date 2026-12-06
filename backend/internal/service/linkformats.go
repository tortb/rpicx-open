package service

import (
	"fmt"
	"html"
	"net/url"
)

type LinkFormats struct {
	URL      string `json:"url"`
	Markdown string `json:"markdown"`
	HTML     string `json:"html"`
	BBCode   string `json:"bbcode"`
}

func GenerateLinkFormats(rawURL, alt string) (LinkFormats, error) {
	if _, err := url.ParseRequestURI(rawURL); err != nil {
		return LinkFormats{}, err
	}
	escapedAlt := html.EscapeString(alt)
	return LinkFormats{URL: rawURL, Markdown: fmt.Sprintf("![%s](%s)", alt, rawURL), HTML: fmt.Sprintf("<img src=\"%s\" alt=\"%s\">", html.EscapeString(rawURL), escapedAlt), BBCode: fmt.Sprintf("[img]%s[/img]", rawURL)}, nil
}

type PicGoResponse struct {
	Success bool     `json:"success"`
	Result  []string `json:"result"`
	Message string   `json:"message,omitempty"`
}

func PicGoResponseFor(urls []string) PicGoResponse { return PicGoResponse{Success: true, Result: urls} }

type ShareXResponse struct {
	URL string `json:"url"`
}
type TyporaResponse struct {
	URL      string `json:"url"`
	Markdown string `json:"markdown"`
}
