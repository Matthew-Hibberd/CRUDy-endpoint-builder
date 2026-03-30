package app

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type screen int

const (
	screenMain screen = iota
	screenQuery
	screenHeaders
	screenBody
	screenAuth
	screenEnv
	screenSaved
	screenResponse
)

var authOptions = []string{"none", "bearer", "basic", "apikey"}
var methodOptions = []string{"GET", "POST", "PUT", "PATCH", "DELETE"}

const appName = "CRUDy"

type model struct {
	state State

	nameInput textinput.Model
	methodIdx int
	urlInput  textinput.Model
	envInput  textinput.Model

	bodyArea textarea.Model
	envArea  textarea.Model

	queryRows          []kvRow
	headerRows         []kvRow
	selectedQueryRow   int
	selectedHeaderRow  int
	kvEditMode         bool
	kvEditTargetScreen screen
	kvEditRowIndex     int
	kvEditKeyInput     textinput.Model
	kvEditValueInput   textinput.Model
	kvEditFocus        int

	authTypeIdx    int
	bearerInput    textinput.Model
	usernameInput  textinput.Model
	passwordInput  textinput.Model
	apiKeyNameIn   textinput.Model
	apiKeyValueIn  textinput.Model
	apiKeyInTarget textinput.Model

	selectedRequest int
	focusIdx        int
	currentScreen   screen
	insertMode      bool

	response ResponseData
	status   string

	width  int
	height int
}

func NewModel() (tea.Model, error) {
	s, err := loadState()
	if err != nil {
		return nil, err
	}

	m := model{state: s, currentScreen: screenMain, status: "Ready", authTypeIdx: 0, methodIdx: 0}
	m.initControls()
	m.loadIntoForm(RequestConfig{
		Method:      "GET",
		AuthType:    "none",
		APIKeyIn:    "header",
		Environment: "default",
	})

	return m, nil
}

func (m model) Init() tea.Cmd { return nil }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.applyLayout()
		return m, nil
	case tea.KeyMsg:
		if m.isSendKey(msg) {
			m.sendCurrentRequest()
			m.currentScreen = screenResponse
			return m, nil
		}

		if m.kvEditMode {
			return m.updateKVEditor(msg)
		}

		if m.insertMode {
			if msg.String() == "esc" {
				m.insertMode = false
				m.blurAll()
				m.status = "NORMAL"
				return m, nil
			}
			return m.updateInsert(msg)
		}

		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "1":
			m.switchScreen(screenMain)
		case "2":
			m.switchScreen(screenQuery)
		case "3":
			m.switchScreen(screenHeaders)
		case "4":
			m.switchScreen(screenBody)
		case "5":
			m.switchScreen(screenAuth)
		case "6":
			m.switchScreen(screenEnv)
		case "7":
			m.switchScreen(screenSaved)
		case "8":
			m.switchScreen(screenResponse)
		case "h", "[":
			if m.currentScreen == screenAuth && m.focusIdx == 0 {
				m.cycleAuthType(-1)
			} else if m.currentScreen == screenMain && m.focusIdx == 1 {
				m.cycleMethod(-1)
			} else {
				m.switchScreen(m.currentScreen - 1)
			}
		case "l", "]":
			if m.currentScreen == screenAuth && m.focusIdx == 0 {
				m.cycleAuthType(1)
			} else if m.currentScreen == screenMain && m.focusIdx == 1 {
				m.cycleMethod(1)
			} else {
				m.switchScreen(m.currentScreen + 1)
			}
		case "j":
			if m.currentScreen == screenSaved {
				if m.selectedRequest < len(m.state.Requests)-1 {
					m.selectedRequest++
				}
			} else if m.currentScreen == screenQuery {
				if m.selectedQueryRow < len(m.queryRows)-1 {
					m.selectedQueryRow++
				}
			} else if m.currentScreen == screenHeaders {
				if m.selectedHeaderRow < len(m.headerRows)-1 {
					m.selectedHeaderRow++
				}
			} else {
				count := m.fieldCountForScreen()
				if count > 0 {
					m.focusIdx = (m.focusIdx + 1) % count
				}
			}
		case "k":
			if m.currentScreen == screenSaved {
				if m.selectedRequest > 0 {
					m.selectedRequest--
				}
			} else if m.currentScreen == screenQuery {
				if m.selectedQueryRow > 0 {
					m.selectedQueryRow--
				}
			} else if m.currentScreen == screenHeaders {
				if m.selectedHeaderRow > 0 {
					m.selectedHeaderRow--
				}
			} else {
				count := m.fieldCountForScreen()
				if count == 0 {
					break
				}
				m.focusIdx--
				if m.focusIdx < 0 {
					m.focusIdx = count - 1
				}
			}
		case "i":
			if m.currentScreen == screenQuery || m.currentScreen == screenHeaders {
				m.startKVEdit(false)
			} else if m.currentScreen == screenMain && m.focusIdx == 1 {
				m.cycleMethod(1)
			} else if m.currentScreen == screenAuth && m.focusIdx == 0 {
				m.cycleAuthType(1)
			} else if m.fieldCountForScreen() > 0 {
				m.insertMode = true
				m.focusCurrent()
				m.status = "INSERT"
			}
		case "enter":
			if m.currentScreen == screenSaved {
				m.loadSelectedRequest()
			} else if m.currentScreen == screenQuery || m.currentScreen == screenHeaders {
				m.startKVEdit(false)
			} else if m.currentScreen == screenMain && m.focusIdx == 1 {
				m.cycleMethod(1)
			} else if m.currentScreen == screenAuth && m.focusIdx == 0 {
				m.cycleAuthType(1)
			}
		case "a":
			if m.currentScreen == screenQuery || m.currentScreen == screenHeaders {
				m.startKVEdit(true)
			}
		case "s":
			m.saveCurrentRequest()
		case "e":
			m.saveCurrentEnvironment()
		case "n":
			m.loadIntoForm(RequestConfig{Method: "GET", AuthType: "none", APIKeyIn: "header", Environment: "default"})
			m.status = "New request"
		case "d":
			if m.currentScreen == screenSaved {
				deleteRequestByIndex(&m.state, m.selectedRequest)
				if m.selectedRequest >= len(m.state.Requests) && m.selectedRequest > 0 {
					m.selectedRequest--
				}
				if err := saveState(m.state); err != nil {
					m.status = fmt.Sprintf("Delete failed: %v", err)
				} else {
					m.status = "Request deleted"
				}
			} else if m.currentScreen == screenQuery {
				m.deleteSelectedKVRow(screenQuery)
			} else if m.currentScreen == screenHeaders {
				m.deleteSelectedKVRow(screenHeaders)
			}
		case " ":
			if m.currentScreen == screenMain && m.focusIdx == 1 {
				m.cycleMethod(1)
			} else if m.currentScreen == screenAuth && m.focusIdx == 0 {
				m.cycleAuthType(1)
			}
		}
	}

	return m, nil
}

func (m model) View() string {
	styles := makeStyles()
	w := max(20, m.width)

	head := styles.status.Width(w).Render(fmt.Sprintf(" %s | %s | %s ", appName, m.screenTabs(), m.modeLabel()))
	body := styles.pane.Width(max(20, w-2)).Render(m.renderScreen())
	foot := styles.meta.Width(w).Render(strings.Join([]string{
		clipText("status: "+m.status, w),
		clipText("keys: F5 send | 1-8 windows | h/l or [/] switch | j/k move | i edit | esc normal", w),
		clipText("keys: s save request | e save env | enter load/edit | a add row | d delete row | method/auth: enter/h/l", w),
	}, "\n"))

	return lipgloss.JoinVertical(lipgloss.Left, head, body, foot)
}

func (m *model) initControls() {
	m.nameInput = newInput("Name")
	m.urlInput = newInput("URL")
	m.envInput = newInput("Environment")

	m.bearerInput = newInput("Bearer Token")
	m.usernameInput = newInput("Basic Username")
	m.passwordInput = newInput("Basic Password")
	m.apiKeyNameIn = newInput("API Key Name")
	m.apiKeyValueIn = newInput("API Key Value")
	m.apiKeyInTarget = newInput("API Key In")

	m.bodyArea = newArea("JSON body")
	m.envArea = newArea("Env vars: KEY=value")

	m.kvEditKeyInput = newInput("key")
	m.kvEditValueInput = newInput("value")

	m.applyLayout()
	m.blurAll()
}

func newInput(placeholder string) textinput.Model {
	in := textinput.New()
	in.Prompt = ""
	in.Placeholder = placeholder
	in.CharLimit = 4096
	return in
}

func newArea(placeholder string) textarea.Model {
	ta := textarea.New()
	ta.Placeholder = placeholder
	ta.ShowLineNumbers = false
	ta.SetHeight(8)
	return ta
}

func (m *model) applyLayout() {
	w := m.width
	h := m.height
	if w == 0 {
		w = 90
	}
	if h == 0 {
		h = 24
	}

	inputW := clamp(w-22, 10, 120)
	areaW := clamp(w-8, 12, 140)
	areaH := clamp(h-9, 4, 18)

	for _, in := range []*textinput.Model{
		&m.nameInput, &m.urlInput, &m.envInput,
		&m.bearerInput, &m.usernameInput, &m.passwordInput,
		&m.apiKeyNameIn, &m.apiKeyValueIn, &m.apiKeyInTarget,
	} {
		in.Width = inputW
	}

	m.kvEditKeyInput.Width = clamp(w-18, 8, 80)
	m.kvEditValueInput.Width = clamp(w-18, 8, 80)

	for _, ta := range []*textarea.Model{&m.bodyArea, &m.envArea} {
		ta.SetWidth(areaW)
		ta.SetHeight(areaH)
	}
}

func (m *model) switchScreen(next screen) {
	if next < screenMain {
		next = screenResponse
	}
	if next > screenResponse {
		next = screenMain
	}
	m.currentScreen = next
	m.focusIdx = 0
	m.insertMode = false
	m.kvEditMode = false
	m.blurAll()
	m.status = "Screen: " + m.screenName(next)
}

func (m model) screenName(s screen) string {
	names := []string{"Main", "Query", "Headers", "Body", "Auth", "Env", "Saved", "Response"}
	return names[int(s)]
}

func (m model) screenTabs() string {
	parts := []string{}
	for i := screenMain; i <= screenResponse; i++ {
		label := fmt.Sprintf("%d:%s", int(i)+1, m.screenName(i))
		if i == m.currentScreen {
			label = "[" + label + "]"
		}
		parts = append(parts, label)
	}
	return strings.Join(parts, " ")
}

func (m model) modeLabel() string {
	if m.kvEditMode {
		return "ROW-EDIT"
	}
	if m.insertMode {
		return "INSERT"
	}
	return "NORMAL"
}

func (m model) authType() string {
	if m.authTypeIdx < 0 || m.authTypeIdx >= len(authOptions) {
		return "none"
	}
	return authOptions[m.authTypeIdx]
}

func (m model) method() string {
	if m.methodIdx < 0 || m.methodIdx >= len(methodOptions) {
		return "GET"
	}
	return methodOptions[m.methodIdx]
}

func (m *model) setMethod(v string) {
	v = strings.ToUpper(strings.TrimSpace(v))
	for i, option := range methodOptions {
		if option == v {
			m.methodIdx = i
			return
		}
	}
	m.methodIdx = 0
}

func (m *model) cycleMethod(delta int) {
	n := len(methodOptions)
	if n == 0 {
		return
	}
	m.methodIdx = (m.methodIdx + delta + n) % n
	m.status = "Method: " + m.method()
}

func (m *model) setAuthType(v string) {
	v = strings.ToLower(strings.TrimSpace(v))
	for i, option := range authOptions {
		if option == v {
			m.authTypeIdx = i
			return
		}
	}
	m.authTypeIdx = 0
}

func (m *model) cycleAuthType(delta int) {
	n := len(authOptions)
	if n == 0 {
		return
	}
	m.authTypeIdx = (m.authTypeIdx + delta + n) % n
	if m.focusIdx >= m.fieldCountForScreen() {
		m.focusIdx = m.fieldCountForScreen() - 1
	}
	m.status = "Auth: " + m.authType()
}

func (m model) authFieldOrder() []string {
	switch m.authType() {
	case "bearer":
		return []string{"bearer"}
	case "basic":
		return []string{"username", "password"}
	case "apikey":
		return []string{"apikey_name", "apikey_value", "apikey_in"}
	default:
		return []string{}
	}
}

func (m model) fieldCountForScreen() int {
	switch m.currentScreen {
	case screenMain:
		return 4
	case screenQuery:
		return 0
	case screenHeaders:
		return 0
	case screenBody:
		return 1
	case screenAuth:
		return 1 + len(m.authFieldOrder())
	case screenEnv:
		return 2
	default:
		return 0
	}
}

func (m *model) blurAll() {
	for _, in := range []*textinput.Model{
		&m.nameInput, &m.urlInput, &m.envInput,
		&m.bearerInput, &m.usernameInput, &m.passwordInput,
		&m.apiKeyNameIn, &m.apiKeyValueIn, &m.apiKeyInTarget,
	} {
		in.Blur()
	}
	m.bodyArea.Blur()
	m.envArea.Blur()
	m.kvEditKeyInput.Blur()
	m.kvEditValueInput.Blur()
}

func (m *model) focusCurrent() {
	m.blurAll()
	switch m.currentScreen {
	case screenMain:
		switch m.focusIdx {
		case 0:
			m.nameInput.Focus()
		case 2:
			m.urlInput.Focus()
		case 3:
			m.envInput.Focus()
		}
	case screenBody:
		m.bodyArea.Focus()
	case screenAuth:
		if m.focusIdx == 0 {
			return
		}
		fields := m.authFieldOrder()
		if m.focusIdx-1 < 0 || m.focusIdx-1 >= len(fields) {
			return
		}
		field := fields[m.focusIdx-1]
		switch field {
		case "bearer":
			m.bearerInput.Focus()
		case "username":
			m.usernameInput.Focus()
		case "password":
			m.passwordInput.Focus()
		case "apikey_name":
			m.apiKeyNameIn.Focus()
		case "apikey_value":
			m.apiKeyValueIn.Focus()
		case "apikey_in":
			m.apiKeyInTarget.Focus()
		}
	case screenEnv:
		if m.focusIdx == 0 {
			m.envInput.Focus()
		} else {
			m.envArea.Focus()
		}
	}
}

func (m *model) updateInsert(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch m.currentScreen {
	case screenMain:
		switch m.focusIdx {
		case 0:
			m.nameInput, cmd = m.nameInput.Update(msg)
		case 2:
			m.urlInput, cmd = m.urlInput.Update(msg)
		case 3:
			m.envInput, cmd = m.envInput.Update(msg)
		}
	case screenBody:
		m.bodyArea, cmd = m.bodyArea.Update(msg)
	case screenAuth:
		if m.focusIdx == 0 {
			return m, nil
		}
		fields := m.authFieldOrder()
		if m.focusIdx-1 < 0 || m.focusIdx-1 >= len(fields) {
			return m, nil
		}
		field := fields[m.focusIdx-1]
		switch field {
		case "bearer":
			m.bearerInput, cmd = m.bearerInput.Update(msg)
		case "username":
			m.usernameInput, cmd = m.usernameInput.Update(msg)
		case "password":
			m.passwordInput, cmd = m.passwordInput.Update(msg)
		case "apikey_name":
			m.apiKeyNameIn, cmd = m.apiKeyNameIn.Update(msg)
		case "apikey_value":
			m.apiKeyValueIn, cmd = m.apiKeyValueIn.Update(msg)
		case "apikey_in":
			m.apiKeyInTarget, cmd = m.apiKeyInTarget.Update(msg)
		}
	case screenEnv:
		if m.focusIdx == 0 {
			m.envInput, cmd = m.envInput.Update(msg)
		} else {
			m.envArea, cmd = m.envArea.Update(msg)
		}
	}
	return m, cmd
}

func (m model) renderScreen() string {
	switch m.currentScreen {
	case screenMain:
		methodPrefix := "  "
		if m.focusIdx == 1 {
			methodPrefix = "> "
		}
		methodRow := fmt.Sprintf("%sMethod: < %s >", methodPrefix, m.method())
		return strings.Join([]string{
			"Main",
			m.renderLine(0, "Name", m.nameInput),
			methodRow,
			m.renderLine(2, "URL", m.urlInput),
			m.renderLine(3, "Environment", m.envInput),
			"",
			"Use Enter/H/L on Method to switch.",
		}, "\n")
	case screenQuery:
		return m.renderJSONKVScreen("Query Params", m.queryRows, m.selectedQueryRow)
	case screenHeaders:
		return m.renderJSONKVScreen("Headers", m.headerRows, m.selectedHeaderRow)
	case screenBody:
		return m.renderBodyScreen()
	case screenAuth:
		return m.renderAuthScreen()
	case screenEnv:
		title := "Environment"
		name := m.renderLine(0, "Name", m.envInput)
		vars := m.renderAreaLine(1, "Vars", m.envArea)
		return strings.Join([]string{title, name, vars}, "\n")
	case screenSaved:
		rows := []string{"Saved Requests"}
		if len(m.state.Requests) == 0 {
			rows = append(rows, "(none)")
		}
		for i, req := range m.state.Requests {
			prefix := "  "
			if i == m.selectedRequest {
				prefix = "> "
			}
			rows = append(rows, prefix+clipText(strings.ToUpper(req.Method)+" "+req.Name, max(10, m.width-10)))
		}
		rows = append(rows, "", "Enter=load  d=delete")
		return strings.Join(rows, "\n")
	case screenResponse:
		return m.renderResponseScreen()
	default:
		return ""
	}
}

func (m model) renderAuthScreen() string {
	rows := []string{"Auth"}
	prefix := "  "
	if m.focusIdx == 0 {
		prefix = "> "
	}
	rows = append(rows, fmt.Sprintf("%sAuth Type: < %s >", prefix, m.authType()))

	fields := m.authFieldOrder()
	for i, field := range fields {
		idx := i + 1
		switch field {
		case "bearer":
			rows = append(rows, m.renderLine(idx, "Bearer Token", m.bearerInput))
		case "username":
			rows = append(rows, m.renderLine(idx, "Username", m.usernameInput))
		case "password":
			rows = append(rows, m.renderLine(idx, "Password", m.passwordInput))
		case "apikey_name":
			rows = append(rows, m.renderLine(idx, "API Key Name", m.apiKeyNameIn))
		case "apikey_value":
			rows = append(rows, m.renderLine(idx, "API Key Value", m.apiKeyValueIn))
		case "apikey_in":
			rows = append(rows, m.renderLine(idx, "API Key In (header/query)", m.apiKeyInTarget))
		}
	}

	rows = append(rows, "", "Use Enter/H/L on Auth Type to switch.")
	return strings.Join(rows, "\n")
}

func (m model) renderLine(idx int, label string, in textinput.Model) string {
	p := "  "
	if m.focusIdx == idx {
		p = "> "
	}
	if m.insertMode && m.focusIdx == idx {
		return fmt.Sprintf("%s%s: %s", p, label, in.View())
	}
	v := strings.TrimSpace(in.Value())
	if v == "" {
		v = "(empty)"
	}
	return fmt.Sprintf("%s%s: %s", p, label, clipText(v, max(10, m.width-18)))
}

func (m model) renderAreaScreen(title string, idx int, ta textarea.Model) string {
	if m.insertMode && m.focusIdx == idx {
		return title + "\n" + ta.View()
	}
	return title + "\n" + m.renderAreaLine(idx, "Value", ta)
}

func (m model) renderJSONKVScreen(title string, rows []kvRow, selected int) string {
	if m.kvEditMode && m.kvEditTargetScreen == m.currentScreen {
		focusKey := "  "
		focusValue := "  "
		if m.kvEditFocus == 0 {
			focusKey = "> "
		} else {
			focusValue = "> "
		}
		return strings.Join([]string{
			title,
			"Edit Row",
			focusKey + "Key: " + m.kvEditKeyInput.View(),
			focusValue + "Value: " + m.kvEditValueInput.View(),
			"",
			"Enter=save  Esc=cancel  Tab=switch field",
		}, "\n")
	}

	if len(rows) == 0 {
		return strings.Join([]string{
			title,
			"(empty)",
			"",
			"a=add row  i/enter=edit selected  d=delete selected",
		}, "\n")
	}

	return strings.Join([]string{
		title,
		renderKVTable(rows, selected, max(20, m.width-8)),
		"",
		"a=add row  i/enter=edit selected  d=delete selected",
	}, "\n")
}

func (m model) renderBodyScreen() string {
	if m.insertMode && m.focusIdx == 0 {
		return "Body\n" + m.bodyArea.View()
	}

	raw := strings.TrimSpace(m.bodyArea.Value())
	if raw == "" {
		return strings.Join([]string{
			"Body",
			"(empty)",
			"",
			"i=edit JSON  F5=send",
		}, "\n")
	}

	pretty, err := normalizeJSONText(raw)
	if err != nil {
		return strings.Join([]string{
			"Body",
			"Invalid JSON",
			clipText(err.Error(), max(10, m.width-6)),
			"",
			"i=edit JSON  F5=send",
		}, "\n")
	}

	maxRows := clamp(m.height-10, 4, 20)
	return strings.Join([]string{
		"Body",
		joinFirstLines(pretty, maxRows),
		"",
		"i=edit JSON  F5=send",
	}, "\n")
}

func (m model) renderAreaLine(idx int, label string, ta textarea.Model) string {
	p := "  "
	if m.focusIdx == idx {
		p = "> "
	}
	value := strings.TrimSpace(ta.Value())
	if value == "" {
		value = "(empty)"
	} else {
		value = compactBlock(value, 3)
	}
	return fmt.Sprintf("%s%s: %s", p, label, clipText(value, max(10, m.width-18)))
}

func (m model) renderResponseScreen() string {
	if m.response.Err != nil {
		return "Response\n" + m.response.Err.Error()
	}
	if m.response.StatusLine == "" {
		return "Response\nNo request sent yet"
	}

	maxRows := clamp(m.height-10, 4, 20)
	body := joinFirstLines(m.response.Body, maxRows)
	if body == "" {
		body = "(empty body)"
	}
	meta := fmt.Sprintf("%s | %s | %d bytes", m.response.StatusLine, m.response.Duration.Round(time.Millisecond), m.response.Size)

	return strings.Join([]string{
		"Response",
		meta,
		"",
		"Body:",
		body,
	}, "\n")
}

func (m *model) loadIntoForm(req RequestConfig) {
	m.nameInput.SetValue(req.Name)
	m.setMethod(req.Method)
	m.urlInput.SetValue(req.URL)
	m.envInput.SetValue(req.Environment)

	m.queryRows = parseRowsFlexible(req.QueryParams, false)
	m.headerRows = parseRowsFlexible(req.Headers, true)
	m.selectedQueryRow = clamp(m.selectedQueryRow, 0, max(0, len(m.queryRows)-1))
	m.selectedHeaderRow = clamp(m.selectedHeaderRow, 0, max(0, len(m.headerRows)-1))
	m.bodyArea.SetValue(req.Body)

	m.setAuthType(req.AuthType)
	m.bearerInput.SetValue(req.BearerToken)
	m.usernameInput.SetValue(req.Username)
	m.passwordInput.SetValue(req.Password)
	m.apiKeyNameIn.SetValue(req.APIKeyName)
	m.apiKeyValueIn.SetValue(req.APIKeyValue)
	m.apiKeyInTarget.SetValue(req.APIKeyIn)

	env := getEnvironment(m.state, req.Environment)
	m.envArea.SetValue(envText(env.Vars))
}

func (m model) currentRequest() RequestConfig {
	return RequestConfig{
		Name:        strings.TrimSpace(m.nameInput.Value()),
		Method:      m.method(),
		URL:         strings.TrimSpace(m.urlInput.Value()),
		Environment: strings.TrimSpace(m.envInput.Value()),
		QueryParams: rowsToJSONString(m.queryRows),

		AuthType:    m.authType(),
		BearerToken: strings.TrimSpace(m.bearerInput.Value()),
		Username:    strings.TrimSpace(m.usernameInput.Value()),
		Password:    strings.TrimSpace(m.passwordInput.Value()),
		APIKeyName:  strings.TrimSpace(m.apiKeyNameIn.Value()),
		APIKeyValue: strings.TrimSpace(m.apiKeyValueIn.Value()),
		APIKeyIn:    strings.TrimSpace(m.apiKeyInTarget.Value()),
		Headers:     rowsToJSONString(m.headerRows),
		Body:        m.bodyArea.Value(),
	}
}

func (m *model) saveCurrentRequest() {
	req := m.currentRequest()
	if req.Name == "" {
		req.Name = fmt.Sprintf("request-%d", len(m.state.Requests)+1)
		m.nameInput.SetValue(req.Name)
	}
	if !isValidMethod(req.Method) {
		m.status = "Method must be GET/POST/PUT/PATCH/DELETE"
		return
	}

	upsertRequest(&m.state, req)
	if err := saveState(m.state); err != nil {
		m.status = fmt.Sprintf("Save failed: %v", err)
		return
	}
	m.status = "Request saved"
}

func (m *model) saveCurrentEnvironment() {
	name := strings.TrimSpace(m.envInput.Value())
	if name == "" {
		name = "default"
		m.envInput.SetValue(name)
	}
	env := Environment{Name: name, Vars: parseEnvText(m.envArea.Value())}
	upsertEnvironment(&m.state, env)
	if err := saveState(m.state); err != nil {
		m.status = fmt.Sprintf("Env save failed: %v", err)
		return
	}
	m.status = "Environment saved"
}

func (m *model) loadSelectedRequest() {
	if len(m.state.Requests) == 0 || m.selectedRequest < 0 || m.selectedRequest >= len(m.state.Requests) {
		m.status = "No request selected"
		return
	}
	m.loadIntoForm(m.state.Requests[m.selectedRequest])
	m.currentScreen = screenMain
	m.status = "Request loaded"
}

func (m *model) sendCurrentRequest() {
	req := m.currentRequest()
	if req.URL == "" {
		m.status = "URL is required"
		m.response = ResponseData{Err: fmt.Errorf("URL is required")}
		return
	}
	if !isValidMethod(req.Method) {
		m.status = "Method must be GET/POST/PUT/PATCH/DELETE"
		m.response = ResponseData{Err: fmt.Errorf("method must be GET/POST/PUT/PATCH/DELETE")}
		return
	}

	normalized, err := normalizeURL(req.URL)
	if err != nil {
		m.status = "Invalid URL"
		m.response = ResponseData{Err: fmt.Errorf("invalid URL")}
		return
	}
	req.URL = normalized

	envName := req.Environment
	if envName == "" {
		envName = "default"
	}
	m.response = sendRequest(req, getEnvironment(m.state, envName))
	if m.response.Err != nil {
		m.status = "Request failed"
		return
	}
	m.status = "Request sent"
}

func (m model) isSendKey(msg tea.KeyMsg) bool {
	return msg.String() == "f5"
}

func (m *model) updateKVEditor(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	s := msg.String()
	if s == "esc" {
		m.kvEditMode = false
		m.blurAll()
		m.status = "Edit canceled"
		return m, nil
	}
	if s == "tab" {
		m.kvEditFocus = 1 - m.kvEditFocus
		if m.kvEditFocus == 0 {
			m.kvEditValueInput.Blur()
			m.kvEditKeyInput.Focus()
		} else {
			m.kvEditKeyInput.Blur()
			m.kvEditValueInput.Focus()
		}
		return m, nil
	}
	if s == "enter" {
		if strings.TrimSpace(m.kvEditKeyInput.Value()) == "" {
			m.status = "Key is required"
			return m, nil
		}
		row := kvRow{key: strings.TrimSpace(m.kvEditKeyInput.Value()), value: strings.TrimSpace(m.kvEditValueInput.Value())}
		if m.kvEditTargetScreen == screenQuery {
			upsertKVAt(&m.queryRows, m.kvEditRowIndex, row)
			m.selectedQueryRow = clamp(m.kvEditRowIndex, 0, max(0, len(m.queryRows)-1))
		} else if m.kvEditTargetScreen == screenHeaders {
			upsertKVAt(&m.headerRows, m.kvEditRowIndex, row)
			m.selectedHeaderRow = clamp(m.kvEditRowIndex, 0, max(0, len(m.headerRows)-1))
		}
		m.kvEditMode = false
		m.blurAll()
		m.status = "Row saved"
		return m, nil
	}

	var cmd tea.Cmd
	if m.kvEditFocus == 0 {
		m.kvEditKeyInput, cmd = m.kvEditKeyInput.Update(msg)
	} else {
		m.kvEditValueInput, cmd = m.kvEditValueInput.Update(msg)
	}
	return m, cmd
}

func (m *model) startKVEdit(addNew bool) {
	if m.currentScreen != screenQuery && m.currentScreen != screenHeaders {
		return
	}
	rows := m.queryRows
	selected := m.selectedQueryRow
	if m.currentScreen == screenHeaders {
		rows = m.headerRows
		selected = m.selectedHeaderRow
	}

	idx := selected
	key := ""
	value := ""
	if addNew || len(rows) == 0 {
		idx = len(rows)
	} else if selected >= 0 && selected < len(rows) {
		key = rows[selected].key
		value = rows[selected].value
	}

	m.kvEditMode = true
	m.kvEditTargetScreen = m.currentScreen
	m.kvEditRowIndex = idx
	m.kvEditFocus = 0
	m.kvEditKeyInput.SetValue(key)
	m.kvEditValueInput.SetValue(value)
	m.kvEditValueInput.Blur()
	m.kvEditKeyInput.Focus()
	m.status = "Edit row"
}

func (m *model) deleteSelectedKVRow(which screen) {
	if which == screenQuery {
		if len(m.queryRows) == 0 {
			return
		}
		idx := clamp(m.selectedQueryRow, 0, len(m.queryRows)-1)
		m.queryRows = append(m.queryRows[:idx], m.queryRows[idx+1:]...)
		m.selectedQueryRow = clamp(idx, 0, max(0, len(m.queryRows)-1))
		m.status = "Query row deleted"
		return
	}
	if which == screenHeaders {
		if len(m.headerRows) == 0 {
			return
		}
		idx := clamp(m.selectedHeaderRow, 0, len(m.headerRows)-1)
		m.headerRows = append(m.headerRows[:idx], m.headerRows[idx+1:]...)
		m.selectedHeaderRow = clamp(idx, 0, max(0, len(m.headerRows)-1))
		m.status = "Header row deleted"
	}
}

type uiStyles struct {
	pane   lipgloss.Style
	status lipgloss.Style
	meta   lipgloss.Style
}

func makeStyles() uiStyles {
	line := lipgloss.Color("240")
	soft := lipgloss.Color("252")
	muted := lipgloss.Color("245")

	return uiStyles{
		pane:   lipgloss.NewStyle().Border(lipgloss.NormalBorder()).BorderForeground(line).Padding(0, 1),
		status: lipgloss.NewStyle().Foreground(soft).Background(lipgloss.Color("238")),
		meta:   lipgloss.NewStyle().Foreground(muted),
	}
}

func compactBlock(s string, maxRows int) string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return ""
	}
	lines := strings.Split(trimmed, "\n")
	if len(lines) > maxRows {
		lines = lines[:maxRows]
	}
	return strings.Join(lines, " | ")
}

func clipText(s string, width int) string {
	if width < 4 {
		return s
	}
	r := []rune(s)
	if len(r) <= width {
		return s
	}
	return string(r[:width-3]) + "..."
}

func joinFirstLines(s string, n int) string {
	if n <= 0 {
		return ""
	}
	lines := strings.Split(s, "\n")
	if len(lines) <= n {
		return s
	}
	out := append([]string{}, lines[:n-1]...)
	out = append(out, "... (truncated)")
	return strings.Join(out, "\n")
}

type kvRow struct {
	key   string
	value string
}

func parseJSONRows(raw string) ([]kvRow, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []kvRow{}, nil
	}

	obj := map[string]any{}
	if err := json.Unmarshal([]byte(raw), &obj); err != nil {
		return nil, err
	}

	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	rows := make([]kvRow, 0, len(keys))
	for _, k := range keys {
		rows = append(rows, kvRow{key: k, value: jsonValueToString(obj[k])})
	}

	return rows, nil
}

func jsonValueToString(v any) string {
	s, ok := v.(string)
	if ok {
		return s
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}

func renderKVTable(rows []kvRow, selected int, width int) string {
	keyWidth := clamp(width/3, 8, 24)
	valueWidth := max(8, width-keyWidth-7)

	lines := []string{
		"  " + padRight("Key", keyWidth) + " | " + padRight("Value", valueWidth),
		"--" + strings.Repeat("-", keyWidth) + "-+-" + strings.Repeat("-", valueWidth),
	}

	for i, row := range rows {
		marker := "  "
		if i == selected {
			marker = "> "
		}
		lines = append(lines, marker+padRight(clipText(row.key, keyWidth), keyWidth)+" | "+padRight(clipText(row.value, valueWidth), valueWidth))
	}

	return strings.Join(lines, "\n")
}

func rowsToJSONString(rows []kvRow) string {
	if len(rows) == 0 {
		return ""
	}
	obj := map[string]string{}
	for _, row := range rows {
		k := strings.TrimSpace(row.key)
		if k == "" {
			continue
		}
		obj[k] = row.value
	}
	if len(obj) == 0 {
		return ""
	}
	b, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		return ""
	}
	return string(b)
}

func parseRowsFlexible(raw string, isHeaders bool) []kvRow {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []kvRow{}
	}

	rows, err := parseJSONRows(raw)
	if err == nil {
		return rows
	}

	lines := strings.Split(raw, "\n")
	parsed := []kvRow{}
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		sep := "="
		if isHeaders {
			sep = ":"
		}
		parts := strings.SplitN(line, sep, 2)
		if len(parts) != 2 {
			continue
		}
		k := strings.TrimSpace(parts[0])
		v := strings.TrimSpace(parts[1])
		if k == "" {
			continue
		}
		parsed = append(parsed, kvRow{key: k, value: v})
	}
	return parsed
}

func upsertKVAt(rows *[]kvRow, idx int, row kvRow) {
	if idx < 0 {
		idx = 0
	}
	if idx >= len(*rows) {
		*rows = append(*rows, row)
		return
	}
	(*rows)[idx] = row
}

func padRight(s string, width int) string {
	r := []rune(s)
	if len(r) >= width {
		return string(r[:width])
	}
	return s + strings.Repeat(" ", width-len(r))
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
