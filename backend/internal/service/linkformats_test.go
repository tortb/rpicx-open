package service

import "testing"

func TestGenerateLinkFormats(t *testing.T) {
	formats, err := GenerateLinkFormats("https://img.example/a.jpg", "A & B")
	if err != nil {
		t.Fatal(err)
	}
	if formats.URL == "" || formats.Markdown != "![A & B](https://img.example/a.jpg)" || formats.HTML == "" || formats.BBCode != "[img]https://img.example/a.jpg[/img]" {
		t.Fatalf("formats=%+v", formats)
	}
}
func TestAdapterResponses(t *testing.T) {
	picgo := PicGoResponseFor([]string{"https://img.example/a.jpg"})
	if !picgo.Success || len(picgo.Result) != 1 {
		t.Fatalf("picgo=%+v", picgo)
	}
}
