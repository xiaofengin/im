package message

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	"github.com/xiaofeng/im/server/pkg/errs"
)

func TestValidateContentFields(t *testing.T) {
	svc := &Service{}
	image := func(edit func(*messagev1.ImageContent)) proto.Message {
		c := &messagev1.ImageContent{
			Url: "https://media.example.com/image.jpg", ThumbUrl: "https://media.example.com/thumb.jpg",
			Width: 640, Height: 480, Size: 1024, Format: "jpg",
		}
		if edit != nil {
			edit(c)
		}
		return c
	}
	voice := func(edit func(*messagev1.VoiceContent)) proto.Message {
		c := &messagev1.VoiceContent{
			Url: "https://media.example.com/voice.m4a", DurationMs: 1000, Size: 2048, Format: "m4a",
		}
		if edit != nil {
			edit(c)
		}
		return c
	}
	video := func(edit func(*messagev1.VideoContent)) proto.Message {
		c := &messagev1.VideoContent{
			Url: "https://media.example.com/video.mp4", CoverUrl: "https://media.example.com/cover.jpg",
			DurationMs: 2000, Width: 1280, Height: 720, Size: 4096,
		}
		if edit != nil {
			edit(c)
		}
		return c
	}
	file := func(edit func(*messagev1.FileContent)) proto.Message {
		c := &messagev1.FileContent{
			Url: "https://media.example.com/report.pdf", Name: "report.pdf", Size: 8192, Mime: "application/pdf",
		}
		if edit != nil {
			edit(c)
		}
		return c
	}

	cases := []struct {
		name    string
		typ     messagev1.MsgType
		content proto.Message
		valid   bool
	}{
		{"图片可选缩略图为空", messagev1.MsgType_MSG_IMAGE, image(func(c *messagev1.ImageContent) { c.ThumbUrl = "" }), true},
		{"图片 URL 为空", messagev1.MsgType_MSG_IMAGE, image(func(c *messagev1.ImageContent) { c.Url = "" }), false},
		{"图片 URL 协议非法", messagev1.MsgType_MSG_IMAGE, image(func(c *messagev1.ImageContent) { c.Url = "ftp://media.example.com/a.jpg" }), false},
		{"图片 URL 缺少主机", messagev1.MsgType_MSG_IMAGE, image(func(c *messagev1.ImageContent) { c.Url = "https:///a.jpg" }), false},
		{"图片 URL 过长", messagev1.MsgType_MSG_IMAGE, image(func(c *messagev1.ImageContent) {
			c.Url = "https://media.example.com/" + strings.Repeat("a", maxContentURLLen)
		}), false},
		{"图片缩略图非法", messagev1.MsgType_MSG_IMAGE, image(func(c *messagev1.ImageContent) { c.ThumbUrl = "not a url" }), false},
		{"图片宽度为零", messagev1.MsgType_MSG_IMAGE, image(func(c *messagev1.ImageContent) { c.Width = 0 }), false},
		{"图片高度为零", messagev1.MsgType_MSG_IMAGE, image(func(c *messagev1.ImageContent) { c.Height = 0 }), false},
		{"图片大小为零", messagev1.MsgType_MSG_IMAGE, image(func(c *messagev1.ImageContent) { c.Size = 0 }), false},
		{"图片格式为空", messagev1.MsgType_MSG_IMAGE, image(func(c *messagev1.ImageContent) { c.Format = "" }), false},
		{"图片格式非法", messagev1.MsgType_MSG_IMAGE, image(func(c *messagev1.ImageContent) { c.Format = "j p g" }), false},
		{"图片格式过长", messagev1.MsgType_MSG_IMAGE, image(func(c *messagev1.ImageContent) { c.Format = strings.Repeat("j", maxFormatLen+1) }), false},
		{"语音 HTTP URL", messagev1.MsgType_MSG_VOICE, voice(func(c *messagev1.VoiceContent) { c.Url = "http://127.0.0.1:9000/voice.m4a" }), true},
		{"语音时长为零", messagev1.MsgType_MSG_VOICE, voice(func(c *messagev1.VoiceContent) { c.DurationMs = 0 }), false},
		{"语音大小为零", messagev1.MsgType_MSG_VOICE, voice(func(c *messagev1.VoiceContent) { c.Size = 0 }), false},
		{"语音格式为空", messagev1.MsgType_MSG_VOICE, voice(func(c *messagev1.VoiceContent) { c.Format = "" }), false},
		{"视频可选封面为空", messagev1.MsgType_MSG_VIDEO, video(func(c *messagev1.VideoContent) { c.CoverUrl = "" }), true},
		{"视频封面非法", messagev1.MsgType_MSG_VIDEO, video(func(c *messagev1.VideoContent) { c.CoverUrl = "javascript:alert(1)" }), false},
		{"视频时长为零", messagev1.MsgType_MSG_VIDEO, video(func(c *messagev1.VideoContent) { c.DurationMs = 0 }), false},
		{"视频宽度为零", messagev1.MsgType_MSG_VIDEO, video(func(c *messagev1.VideoContent) { c.Width = 0 }), false},
		{"视频高度为零", messagev1.MsgType_MSG_VIDEO, video(func(c *messagev1.VideoContent) { c.Height = 0 }), false},
		{"视频大小为零", messagev1.MsgType_MSG_VIDEO, video(func(c *messagev1.VideoContent) { c.Size = 0 }), false},
		{"Unicode 文件名与 MIME 参数", messagev1.MsgType_MSG_FILE, file(func(c *messagev1.FileContent) {
			c.Name = "季度报告.pdf"
			c.Mime = "application/pdf; charset=utf-8"
		}), true},
		{"文件 URL 为空", messagev1.MsgType_MSG_FILE, file(func(c *messagev1.FileContent) { c.Url = "" }), false},
		{"文件名空白", messagev1.MsgType_MSG_FILE, file(func(c *messagev1.FileContent) { c.Name = " \t " }), false},
		{"文件名含路径", messagev1.MsgType_MSG_FILE, file(func(c *messagev1.FileContent) { c.Name = "../secret" }), false},
		{"文件名含反斜杠", messagev1.MsgType_MSG_FILE, file(func(c *messagev1.FileContent) { c.Name = `dir\secret` }), false},
		{"文件名过长", messagev1.MsgType_MSG_FILE, file(func(c *messagev1.FileContent) { c.Name = strings.Repeat("文", maxFileNameLen+1) }), false},
		{"文件大小为零", messagev1.MsgType_MSG_FILE, file(func(c *messagev1.FileContent) { c.Size = 0 }), false},
		{"MIME 为空", messagev1.MsgType_MSG_FILE, file(func(c *messagev1.FileContent) { c.Mime = "" }), false},
		{"MIME 非法", messagev1.MsgType_MSG_FILE, file(func(c *messagev1.FileContent) { c.Mime = "not-a-mime" }), false},
		{"MIME 过长", messagev1.MsgType_MSG_FILE, file(func(c *messagev1.FileContent) { c.Mime = "application/" + strings.Repeat("x", maxMIMELen) }), false},
		{"命令只带 data", messagev1.MsgType_MSG_COMMAND, &messagev1.CommandContent{Data: []byte{1, 2, 3}}, true},
		{"命令 text 和 data 均为空", messagev1.MsgType_MSG_COMMAND, &messagev1.CommandContent{Extra: []byte("x")}, false},
		{"自定义类型可不带 data", messagev1.MsgType_MSG_CUSTOM, &messagev1.CustomContent{CustomType: "call.invite:v2"}, true},
		{"自定义类型为空", messagev1.MsgType_MSG_CUSTOM, &messagev1.CustomContent{Data: []byte{1}}, false},
		{"自定义类型空白", messagev1.MsgType_MSG_CUSTOM, &messagev1.CustomContent{CustomType: " \t "}, false},
		{"自定义类型过长", messagev1.MsgType_MSG_CUSTOM, &messagev1.CustomContent{CustomType: strings.Repeat("类", maxCustomTypeLen+1)}, false},
		{"自定义类型控制字符", messagev1.MsgType_MSG_CUSTOM, &messagev1.CustomContent{CustomType: "call\ninvite"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			content, marshalErr := proto.Marshal(tc.content)
			if marshalErr != nil {
				t.Fatalf("编码内容: %v", marshalErr)
			}
			err := svc.validateContent(tc.typ, content)
			if tc.valid && err != nil {
				t.Fatalf("合法内容被拒绝: %v", err)
			}
			if !tc.valid && !errs.IsCode(err, commonv1.Code_CODE_MSG_INVALID) {
				t.Fatalf("错误 = %v, want CODE_MSG_INVALID", err)
			}
		})
	}

	if err := svc.validateContent(messagev1.MsgType_MSG_CUSTOM, make([]byte, maxContentBytes+1)); err == nil {
		t.Fatal("超大内容应被拒绝")
	}
}
