package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

var (
	baseURL    = "https://www3.jrhokkaido.co.jp/webunkou/json/senku/senku_%02d.json"
	httpClient = &http.Client{Timeout: 10 * time.Second}
)

type Train struct {
	Name   string `json:"name"`
	HaEki  string `json:"haEki"`
	HaTime string `json:"haTime"`
	ToEki  string `json:"toEki"`
	ToTime string `json:"toTime"`
	Jokyo  string `json:"jokyo"`
}

type Gaikyo struct {
	Time   string `json:"time"`
	Title  string `json:"title"`
	Honbun string `json:"honbun"`
}

type Day struct {
	DateText    string   `json:"dateText"`
	Gaikyo      []Gaikyo `json:"gaikyo"`
	UnkyuTrains []Train  `json:"unkyuTrains"`
	ChienTrains []Train  `json:"chienTrains"`
}

type Response struct {
	Time  string `json:"time"`
	Today Day    `json:"today"`
}

type Line struct {
	ID       int
	Name     string
	Response *Response
	Err      error
	Loading  bool
}

type lineFetchedMsg struct {
	index int
	line  Line
}

var lines = []Line{
	{ID: 1, Name: "特急列車"},
	{ID: 2, Name: "エアポート"},
	{ID: 3, Name: "函館・千歳線"},
	{ID: 4, Name: "学園都市線"},
}

type model struct {
	cursor    int
	scroll    int
	maxScroll int
	lines     []Line
	width     int
	height    int
}

var (
	normalStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	delayStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("11"))
	suspendStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	suspendDelayStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("208"))
	selectedStyle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("14"))
	titleStyle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("15"))
	borderStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
)

func fetchLine(l Line) Line {
	l.Loading = false
	resp, err := httpClient.Get(fmt.Sprintf(baseURL, l.ID))
	if err != nil {
		l.Err = err
		return l
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		l.Err = fmt.Errorf("HTTP %d", resp.StatusCode)
		return l
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		l.Err = err
		return l
	}
	// Remove BOM if present
	body = bytes.TrimPrefix(body, []byte("\xef\xbb\xbf"))
	var r Response
	if err := json.Unmarshal(body, &r); err != nil {
		l.Err = err
		return l
	}
	l.Response = &r
	l.Err = nil
	return l
}

func fetchAllLinesCmd(ls []Line) tea.Cmd {
	cmds := make([]tea.Cmd, len(ls))
	for i, l := range ls {
		idx, line := i, l
		cmds[i] = func() tea.Msg {
			return lineFetchedMsg{index: idx, line: fetchLine(line)}
		}
	}
	return tea.Batch(cmds...)
}

func (m *model) Init() tea.Cmd {
	return fetchAllLinesCmd(m.lines)
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
				m.scroll = 0
			}
		case "down", "j":
			if m.cursor < len(m.lines)-1 {
				m.cursor++
				m.scroll = 0
			}
		case "ctrl+d", "d":
			if m.scroll < m.maxScroll {
				m.scroll += 10
				if m.scroll > m.maxScroll {
					m.scroll = m.maxScroll
				}
			}
		case "ctrl+u", "u":
			if m.scroll > 0 {
				m.scroll -= 10
				if m.scroll < 0 {
					m.scroll = 0
				}
			}
		case "r":
			for i := range m.lines {
				m.lines[i].Loading = true
			}
			return m, fetchAllLinesCmd(m.lines)
		}
	case lineFetchedMsg:
		if msg.index >= 0 && msg.index < len(m.lines) {
			m.lines[msg.index] = msg.line
		}
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
	}
	return m, nil
}

func wrapLine(line string, maxWidth int) []string {
	if maxWidth <= 0 || lipgloss.Width(line) <= maxWidth {
		return []string{line}
	}
	var out []string
	var cur strings.Builder
	curWidth := 0
	runes := []rune(line)
	for i := 0; i < len(runes); {
		// Preserve ANSI escape sequences without counting width
		if runes[i] == '\x1b' && i+1 < len(runes) && runes[i+1] == '[' {
			j := i + 2
			for j < len(runes) && !((runes[j] >= 'A' && runes[j] <= 'Z') || (runes[j] >= 'a' && runes[j] <= 'z')) {
				j++
			}
			if j < len(runes) {
				j++
			}
			for k := i; k < j; k++ {
				cur.WriteRune(runes[k])
			}
			i = j
			continue
		}
		r := runes[i]
		w := lipgloss.Width(string(r))
		if curWidth > 0 && curWidth+w > maxWidth {
			out = append(out, cur.String())
			cur.Reset()
			curWidth = 0
		}
		cur.WriteRune(r)
		curWidth += w
		i++
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

func (m *model) View() tea.View {
	leftWidth := 28
	rightWidth := m.width - leftWidth - 5
	if rightWidth < 20 {
		rightWidth = 40
	}
	contentHeight := m.height - 4
	if contentHeight < 10 {
		contentHeight = 15
	}

	// Left pane
	var left strings.Builder
	left.WriteString(titleStyle.Render("札幌近郊 運行情報") + "\n\n")
	for i, l := range m.lines {
		status := "正常"
		style := normalStyle
		if l.Loading && l.Response == nil {
			status = "取得中..."
			style = borderStyle
		} else if l.Err != nil {
			status = "取得失敗"
			style = suspendStyle
		} else if l.Response != nil {
			hasUnkyu := len(l.Response.Today.UnkyuTrains) > 0
			hasChien := len(l.Response.Today.ChienTrains) > 0
			if hasUnkyu && hasChien {
				status = "運休/遅延"
				style = suspendDelayStyle
			} else if hasUnkyu {
				status = "運休あり"
				style = suspendStyle
			} else if hasChien {
				status = "遅延あり"
				style = delayStyle
			}
		}
		cursor := "  "
		nameStyle := lipgloss.NewStyle()
		if i == m.cursor {
			cursor = "> "
			nameStyle = selectedStyle
		}
		left.WriteString(fmt.Sprintf("%s%s %s\n", cursor, nameStyle.Render(l.Name), style.Render(status)))
	}
	left.WriteString("\n" + borderStyle.Render("j/k:選択 u/d:scroll r:更新 q:終了"))

	// Right pane
	var right strings.Builder
	l := m.lines[m.cursor]
	title := titleStyle.Render(l.Name)
	if l.Response != nil && l.Response.Time != "" {
		title += "  " + borderStyle.Render("最終更新: "+l.Response.Time)
	}
	right.WriteString(title + "\n")
	right.WriteString(borderStyle.Render(strings.Repeat("─", rightWidth-2)) + "\n")

	if l.Loading && l.Response == nil {
		right.WriteString("データ取得中...")
	} else if l.Err != nil && l.Response == nil {
		right.WriteString(suspendStyle.Render(fmt.Sprintf("データ取得に失敗しました: %v", l.Err)))
	} else if l.Response == nil {
		right.WriteString("データ取得中...")
	} else {
		if l.Err != nil {
			right.WriteString(suspendStyle.Render(fmt.Sprintf("更新に失敗しました: %v", l.Err)) + "\n\n")
		}
		if len(l.Response.Today.Gaikyo) > 0 {
			g := l.Response.Today.Gaikyo[0]
			honbun := strings.ReplaceAll(g.Honbun, "<BR>", "\n")
			right.WriteString(honbun + "\n\n")
		}
		if len(l.Response.Today.UnkyuTrains) > 0 {
			right.WriteString(suspendStyle.Render("【運休】") + "\n")
			for _, t := range l.Response.Today.UnkyuTrains {
				right.WriteString(fmt.Sprintf("  %s\n  %s %s → %s %s\n  %s\n\n",
					t.Name, t.HaEki, t.HaTime, t.ToEki, t.ToTime, t.Jokyo))
			}
		}
		if len(l.Response.Today.ChienTrains) > 0 {
			right.WriteString(delayStyle.Render("【遅延】") + "\n")
			for _, t := range l.Response.Today.ChienTrains {
				right.WriteString(fmt.Sprintf("  %s\n  %s %s → %s %s\n  %s\n\n",
					t.Name, t.HaEki, t.HaTime, t.ToEki, t.ToTime, t.Jokyo))
			}
		}
		if len(l.Response.Today.UnkyuTrains) == 0 && len(l.Response.Today.ChienTrains) == 0 {
			right.WriteString(normalStyle.Render("平常運転"))
		}
	}

	// Apply scroll and height limit to right pane
	rightContent := right.String()
	rightLines := strings.Split(rightContent, "\n")
	maxLines := contentHeight - 2
	// Wrap long lines to fit within rightWidth
	var wrappedLines []string
	for _, line := range rightLines {
		wrappedLines = append(wrappedLines, wrapLine(line, rightWidth-2)...)
	}
	m.maxScroll = len(wrappedLines) - maxLines
	if m.maxScroll < 0 {
		m.maxScroll = 0
	}
	if m.scroll > m.maxScroll {
		m.scroll = m.maxScroll
	}
	end := m.scroll + maxLines
	if end > len(wrappedLines) {
		end = len(wrappedLines)
	}
	visibleLines := wrappedLines[m.scroll:end]

	// Style panes with borders
	leftPane := lipgloss.NewStyle().
		Width(leftWidth).
		Height(contentHeight).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("8")).
		Render(left.String())

	rightPane := lipgloss.NewStyle().
		Width(rightWidth).
		Height(contentHeight).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("8")).
		Render(strings.Join(visibleLines, "\n"))

	v := tea.NewView(lipgloss.JoinHorizontal(lipgloss.Top, leftPane, rightPane))
	v.AltScreen = true
	return v
}

func main() {
	for i := range lines {
		lines[i].Loading = true
	}
	p := tea.NewProgram(&model{lines: lines})
	if _, err := p.Run(); err != nil {
		fmt.Println(err)
	}
}
