package ui

import (
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

type Login struct {
	fields        [3]string
	focus         int
	cursor        int
	width, height int
	pending       bool
	Success       bool
	status        string
	signIn        func(server, user, password string) error
}

type loginResult struct{ err error }

func NewLogin(server, user string, signIn func(string, string, string) error) Login {
	m := Login{fields: [3]string{server, user}, width: 80, height: 24, signIn: signIn}
	if server != "" {
		m.focus = 1
	}
	if server != "" && user != "" {
		m.focus = 2
	}
	m.cursor = len([]rune(m.fields[m.focus]))
	return m
}

func (m Login) Init() tea.Cmd { return nil }

func (m Login) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case loginResult:
		m.pending = false
		if msg.err == nil {
			m.Success = true
			return m, tea.Quit
		}
		m.focus = 2
		m.status = msg.err.Error()
	case tea.PasteMsg:
		if !m.pending {
			m.insert(msg.Content)
		}
	case tea.KeyPressMsg:
		key := msg.String()
		if key == "ctrl+c" || (key == "esc" && !m.pending) {
			m.fields[2] = ""
			return m, tea.Quit
		}
		if m.pending {
			return m, nil
		}
		switch key {
		case "enter":
			if m.focus < 2 {
				m.move(1)
				break
			}
			server, user := strings.TrimSpace(m.fields[0]), strings.TrimSpace(m.fields[1])
			for i, value := range []string{server, user, m.fields[2]} {
				if value == "" {
					m.focus, m.cursor = i, len([]rune(m.fields[i]))
					m.status = "请填写" + loginLabels[i]
					return m, nil
				}
			}
			password, signIn := m.fields[2], m.signIn
			m.fields[2], m.cursor = "", 0
			m.pending, m.status = true, "正在登录…"
			return m, func() tea.Msg { return loginResult{signIn(server, user, password)} }
		case "tab", "down":
			m.move(1)
		case "shift+tab", "up":
			m.move(-1)
		case "left":
			m.cursor = max(0, m.cursor-1)
		case "right":
			m.cursor = min(len([]rune(m.fields[m.focus])), m.cursor+1)
		case "home":
			m.cursor = 0
		case "end":
			m.cursor = len([]rune(m.fields[m.focus]))
		case "backspace", "delete":
			value := []rune(m.fields[m.focus])
			index := m.cursor
			if key == "backspace" {
				index--
			}
			if index >= 0 && index < len(value) {
				m.fields[m.focus] = string(append(value[:index], value[index+1:]...))
				m.cursor = index
				m.status = ""
			}
		default:
			m.insert(msg.Text)
		}
	}
	return m, nil
}

var loginLabels = [3]string{"服务器地址", "用户名", "密码"}

func (m *Login) move(step int) {
	m.focus = (m.focus + step + len(m.fields)) % len(m.fields)
	m.cursor = len([]rune(m.fields[m.focus]))
}

func (m *Login) insert(text string) {
	text = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, text)
	if text == "" {
		return
	}
	value := []rune(m.fields[m.focus])
	m.fields[m.focus] = string(value[:m.cursor]) + text + string(value[m.cursor:])
	m.cursor += len([]rune(text))
	m.status = ""
}

func (m Login) View() tea.View {
	if m.width < 32 || m.height < 13 {
		v := tea.NewView("请扩大终端窗口\nCtrl+C 退出")
		v.AltScreen = true
		return v
	}
	w := min(60, m.width-4)
	accent := lipgloss.NewStyle().Foreground(lipgloss.Color("#80d7bd"))
	help := "Tab 切换 · Enter 下一项 / 登录"
	hints := [3]string{"https://nas.example.com", "飞牛账号", "输入密码"}
	rows := []string{accent.Render("fnmusic-tui / 登录"), ""}
	for i, value := range m.fields {
		if i == 2 {
			value = strings.Repeat("•", len([]rune(value)))
		}
		label := "  " + loginLabels[i]
		if i == m.focus {
			runes := []rune(value)
			before := string(runes[:m.cursor])
			after := string(runes[m.cursor:])
			if ansi.StringWidth(before) > w-8 {
				before = ansi.Cut(before, ansi.StringWidth(before)-(w-8), ansi.StringWidth(before))
			}
			value = before + "▏" + after
			if len(runes) == 0 {
				value += hints[i]
			}
			label = accent.Render("> " + loginLabels[i])
		} else if value == "" {
			value = hints[i]
		}
		box := "  [ " + cell(value, w-6) + " ]"
		if i == m.focus {
			box = accent.Render(box)
		}
		rows = append(rows, label, box)
	}
	status := m.status
	if status == "" {
		status = "Esc 退出"
	}
	submit := "  [ 登录 ↵ ]"
	if m.focus == 2 {
		submit = accent.Render(submit)
	}
	rows = append(rows, submit, "", strings.TrimRight(cell(help, w), " "), strings.TrimRight(cell(status, w), " "))
	v := tea.NewView(lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, strings.Join(rows, "\n")))
	v.AltScreen = true
	v.WindowTitle = "fnmusic-tui · 登录"
	return v
}
