package main

// 第 12 页 Bot 头像选项与侧栏/标签共用的头像渲染。
//
// 定稿 12 页的头像选择器有四个选项：#av-eng（默认）、#av-bot2、#av-bot3
// 和 Mio 头像；#59 的 avatar(mio, size) 只提供 Mio 与工程 Bot 两个。
// 这里按定稿的同名 SVG 原样绘制另外两个示例 Bot 头像，并让侧栏与会话标签
// 通过 p12ContactAvatar 跟随 Demo.Contact.Avatar。头像值只存在本地演示
// 状态里，默认 eng，不读写真实账号或头像文件。

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	p12AvatarEng  = "eng"
	p12AvatarBot2 = "bot2"
	p12AvatarBot3 = "bot3"
	p12AvatarMio  = "mio"
)

// p12AvatarChoices 是头像选择器的选项顺序与辅助名称（定稿 12 页从左到右）。
var p12AvatarChoices = []struct {
	ID    string
	Label string
}{
	{p12AvatarEng, "默认工程 Bot 头像"},
	{p12AvatarBot2, "墨绿 Bot 头像"},
	{p12AvatarBot3, "米色 Bot 头像"},
	{p12AvatarMio, "Mio 头像"},
}

// 定稿 12 页 HTML 的 #av-bot2 / #av-bot3 符号，32 单位画布、固定配色。
const p12Bot2AvatarSource = `<svg xmlns="http://www.w3.org/2000/svg" width="32" height="32" viewBox="0 0 32 32">` +
	`<rect width="32" height="32" rx="16" fill="#1D2A24"/>` +
	`<circle cx="16" cy="16.5" r="7.2" fill="#DCECE4"/>` +
	`<circle cx="13.2" cy="15.6" r="1.3" fill="#1D2A24"/>` +
	`<circle cx="18.8" cy="15.6" r="1.3" fill="#1D2A24"/>` +
	`<path d="M13.8 19.3C15 20.2 17 20.2 18.2 19.3" stroke="#2D5A46" stroke-width="1.5" stroke-linecap="round" fill="none"/>` +
	`<path d="M16 7.5V10.2" stroke="#68B894" stroke-width="1.8" stroke-linecap="round"/>` +
	`</svg>`

const p12Bot3AvatarSource = `<svg xmlns="http://www.w3.org/2000/svg" width="32" height="32" viewBox="0 0 32 32">` +
	`<rect width="32" height="32" rx="16" fill="#2A241B"/>` +
	`<rect x="9" y="10.2" width="14" height="13.2" rx="5" fill="#EFE6D6"/>` +
	`<circle cx="13.2" cy="16.2" r="1.35" fill="#2A241B"/>` +
	`<circle cx="18.8" cy="16.2" r="1.35" fill="#2A241B"/>` +
	`<path d="M13.6 19.8H18.4" stroke="#9A7440" stroke-width="1.6" stroke-linecap="round"/>` +
	`</svg>`

var (
	p12Bot2Avatar = ui.MustParseSVG([]byte(p12Bot2AvatarSource))
	p12Bot3Avatar = ui.MustParseSVG([]byte(p12Bot3AvatarSource))
)

// p12NormalizeAvatar 把空值或未知头像值归为默认工程 Bot 头像。
func p12NormalizeAvatar(id string) string {
	switch id {
	case p12AvatarEng, p12AvatarBot2, p12AvatarBot3, p12AvatarMio:
		return id
	}
	return p12AvatarEng
}

// p12Avatar 在当前位置画一个 size DIPs 见方的头像。
func p12Avatar(id string, size float32) {
	if size <= 0 {
		return
	}
	switch p12NormalizeAvatar(id) {
	case p12AvatarMio:
		avatar(true, size)
	case p12AvatarBot2:
		p12AvatarSVG(p12Bot2Avatar, size)
	case p12AvatarBot3:
		p12AvatarSVG(p12Bot3Avatar, size)
	default:
		avatar(false, size)
	}
}

func p12AvatarSVG(svg *ui.SVG, size float32) {
	el := ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true))
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Image(svg, r, ui.Contain)
	})
}

// p12ContactAvatar 画联系人当前保存的头像。调用方放在读取 DemoVersion 的
// 绑定里（ui.Dynamic），保存改名/换头像后侧栏与标签随之重绘。
func p12ContactAvatar(a *App, contactID string, size float32) {
	id := p12AvatarEng
	if d := a.Demo(); d != nil {
		if c := d.Contact(contactID); c != nil && c.Avatar != "" {
			id = c.Avatar
		}
	}
	p12Avatar(id, size)
}
