package main

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

var version = "dev"

const maxRPCFrameBytes = 4 * 1024 * 1024

type rpcRequest struct {
	ID     any            `json:"id"`
	Method string         `json:"method"`
	Params map[string]any `json:"params"`
}

type rpcError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	ID     any       `json:"id,omitempty"`
	OK     bool      `json:"ok"`
	Result any       `json:"result,omitempty"`
	Error  *rpcError `json:"error,omitempty"`
}

type headlessSurface struct {
	ID            string
	Type          string
	Healthy       bool
	LastInputKind string
	LastInput     string
	LastRefreshAt time.Time
}

type headlessPane struct {
	ID               string
	SurfaceOrder     []string
	Surfaces         map[string]*headlessSurface
	FocusedSurfaceID string
}

type headlessWorkspace struct {
	ID            string
	Name          string
	PaneOrder     []string
	Panes         map[string]*headlessPane
	FocusedPaneID string
}

type headlessState struct {
	mu                sync.Mutex
	startedAt         time.Time
	windowID          string
	workspaceOrder    []string
	workspaces        map[string]*headlessWorkspace
	focusedWorkspace  string
	nextWorkspaceName int
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return 2
	}

	switch args[0] {
	case "version":
		_, _ = fmt.Fprintln(stdout, version)
		return 0
	case "serve":
		fs := flag.NewFlagSet("serve", flag.ContinueOnError)
		fs.SetOutput(stderr)
		stdio := fs.Bool("stdio", false, "serve over stdin/stdout")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		if !*stdio {
			_, _ = fmt.Fprintln(stderr, "serve requires --stdio")
			return 2
		}
		if err := runStdioServer(stdin, stdout); err != nil {
			_, _ = fmt.Fprintf(stderr, "serve failed: %v\n", err)
			return 1
		}
		return 0
	default:
		usage(stderr)
		return 2
	}
}

func usage(w io.Writer) {
	_, _ = fmt.Fprintln(w, "Usage:")
	_, _ = fmt.Fprintln(w, "  cmuxd-headless version")
	_, _ = fmt.Fprintln(w, "  cmuxd-headless serve --stdio")
}

func runStdioServer(stdin io.Reader, stdout io.Writer) error {
	server := newRPCServer()
	scanner := bufio.NewScanner(stdin)
	scanner.Buffer(make([]byte, 0, 64*1024), maxRPCFrameBytes)
	writer := bufio.NewWriter(stdout)
	defer writer.Flush()

	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}

		var req rpcRequest
		if err := json.Unmarshal(line, &req); err != nil {
			if err := writeResponse(writer, rpcResponse{
				OK:    false,
				Error: &rpcError{Code: "invalid_request", Message: "invalid JSON request"},
			}); err != nil {
				return err
			}
			continue
		}

		resp := server.handleRequest(req)
		if err := writeResponse(writer, resp); err != nil {
			return err
		}
	}

	if err := scanner.Err(); err != nil {
		if strings.Contains(err.Error(), "token too long") {
			return errors.New("request frame exceeds maximum size")
		}
		return err
	}
	return nil
}

func writeResponse(writer *bufio.Writer, resp rpcResponse) error {
	payload, err := json.Marshal(resp)
	if err != nil {
		return err
	}
	if _, err := writer.Write(payload); err != nil {
		return err
	}
	if err := writer.WriteByte('\n'); err != nil {
		return err
	}
	return writer.Flush()
}

type rpcServer struct {
	state *headlessState
}

func newRPCServer() *rpcServer {
	return &rpcServer{state: newHeadlessState()}
}

func (s *rpcServer) handleRequest(req rpcRequest) rpcResponse {
	if strings.TrimSpace(req.Method) == "" {
		return errorResponse(req.ID, "invalid_params", "method is required")
	}
	if req.Params == nil {
		req.Params = map[string]any{}
	}

	s.state.mu.Lock()
	defer s.state.mu.Unlock()

	switch req.Method {
	case "system.ping":
		return okResponse(req.ID, map[string]any{
			"pong":        true,
			"service":     "cmuxd-headless",
			"time_utc":    time.Now().UTC().Format(time.RFC3339Nano),
			"started_utc": s.state.startedAt.UTC().Format(time.RFC3339Nano),
		})
	case "system.capabilities":
		return okResponse(req.ID, s.systemCapabilities())
	case "system.identify":
		return okResponse(req.ID, s.systemIdentify())
	case "workspace.list":
		return okResponse(req.ID, s.workspaceList())
	case "workspace.create":
		result, err := s.workspaceCreate(req.Params)
		if err != nil {
			return *err
		}
		return okResponse(req.ID, result)
	case "workspace.select":
		result, err := s.workspaceSelect(req.Params)
		if err != nil {
			return *err
		}
		return okResponse(req.ID, result)
	case "workspace.current":
		result, err := s.workspaceCurrent()
		if err != nil {
			return *err
		}
		return okResponse(req.ID, result)
	case "workspace.close":
		result, err := s.workspaceClose(req.Params)
		if err != nil {
			return *err
		}
		return okResponse(req.ID, result)
	case "pane.list":
		result, err := s.paneList(req.Params)
		if err != nil {
			return *err
		}
		return okResponse(req.ID, result)
	case "pane.focus":
		result, err := s.paneFocus(req.Params)
		if err != nil {
			return *err
		}
		return okResponse(req.ID, result)
	case "pane.surfaces":
		result, err := s.paneSurfaces(req.Params)
		if err != nil {
			return *err
		}
		return okResponse(req.ID, result)
	case "pane.create":
		result, err := s.paneCreate(req.Params)
		if err != nil {
			return *err
		}
		return okResponse(req.ID, result)
	case "surface.list":
		result, err := s.surfaceList(req.Params)
		if err != nil {
			return *err
		}
		return okResponse(req.ID, result)
	case "surface.focus":
		result, err := s.surfaceFocus(req.Params)
		if err != nil {
			return *err
		}
		return okResponse(req.ID, result)
	case "surface.create":
		result, err := s.surfaceCreate(req.Params)
		if err != nil {
			return *err
		}
		return okResponse(req.ID, result)
	case "surface.split":
		result, err := s.surfaceSplit(req.Params)
		if err != nil {
			return *err
		}
		return okResponse(req.ID, result)
	case "surface.close":
		result, err := s.surfaceClose(req.Params)
		if err != nil {
			return *err
		}
		return okResponse(req.ID, result)
	case "surface.send_text":
		result, err := s.surfaceSendText(req.Params)
		if err != nil {
			return *err
		}
		return okResponse(req.ID, result)
	case "surface.send_key":
		result, err := s.surfaceSendKey(req.Params)
		if err != nil {
			return *err
		}
		return okResponse(req.ID, result)
	case "surface.refresh":
		result, err := s.surfaceRefresh(req.Params)
		if err != nil {
			return *err
		}
		return okResponse(req.ID, result)
	case "surface.health":
		result, err := s.surfaceHealth(req.Params)
		if err != nil {
			return *err
		}
		return okResponse(req.ID, result)
	default:
		return errorResponse(req.ID, "not_supported", "method not supported")
	}
}

func okResponse(id any, result any) rpcResponse {
	return rpcResponse{ID: id, OK: true, Result: result}
}

func errorResponse(id any, code, message string) rpcResponse {
	return rpcResponse{ID: id, OK: false, Error: &rpcError{Code: code, Message: message}}
}

func newHeadlessState() *headlessState {
	s := &headlessState{
		startedAt:         time.Now().UTC(),
		windowID:          "headless-" + mustUUID(),
		workspaceOrder:    []string{},
		workspaces:        map[string]*headlessWorkspace{},
		focusedWorkspace:  "",
		nextWorkspaceName: 1,
	}
	w := s.createWorkspaceLocked("Workspace 1")
	s.focusedWorkspace = w.ID
	return s
}

func (s *rpcServer) systemCapabilities() map[string]any {
	return map[string]any{
		"runtime": "headless",
		"method_families": []string{
			"system",
			"workspace",
			"pane",
			"surface",
		},
		"methods": []string{
			"system.ping", "system.capabilities", "system.identify",
			"workspace.list", "workspace.create", "workspace.select", "workspace.current", "workspace.close",
			"pane.list", "pane.focus", "pane.surfaces", "pane.create",
			"surface.list", "surface.focus", "surface.split", "surface.create", "surface.close",
			"surface.send_text", "surface.send_key", "surface.refresh", "surface.health",
		},
		"feature_flags": map[string]any{
			"headless":                   true,
			"ui_appkit":                  false,
			"ui_swiftui":                 false,
			"applescript":                false,
			"appleevent":                 false,
			"desktop_update_integration": false,
		},
	}
}

func (s *rpcServer) systemIdentify() map[string]any {
	focused := map[string]any{
		"window_id":    s.state.windowID,
		"workspace_id": nil,
		"pane_id":      nil,
		"surface_id":   nil,
		"surface_type": nil,
	}

	if w, ok := s.state.currentWorkspaceLocked(); ok {
		focused["workspace_id"] = w.ID
		if p, ok := s.state.currentPaneLocked(w); ok {
			focused["pane_id"] = p.ID
			if sf, ok := s.state.currentSurfaceLocked(p); ok {
				focused["surface_id"] = sf.ID
				focused["surface_type"] = sf.Type
			}
		}
	}

	return map[string]any{
		"runtime":     "headless",
		"started_utc": s.state.startedAt.UTC().Format(time.RFC3339Nano),
		"focused":     focused,
	}
}

func (s *rpcServer) workspaceList() map[string]any {
	items := make([]map[string]any, 0, len(s.state.workspaceOrder))
	for idx, workspaceID := range s.state.workspaceOrder {
		w := s.state.workspaces[workspaceID]
		items = append(items, map[string]any{
			"index":                idx + 1,
			"workspace_id":         w.ID,
			"name":                 w.Name,
			"pane_count":           len(w.PaneOrder),
			"surface_count":        countWorkspaceSurfaces(w),
			"is_focused_workspace": w.ID == s.state.focusedWorkspace,
		})
	}
	return map[string]any{"workspaces": items}
}

func (s *rpcServer) workspaceCreate(params map[string]any) (map[string]any, *rpcResponse) {
	name, _ := firstString(params, "name")
	if strings.TrimSpace(name) == "" {
		name = fmt.Sprintf("Workspace %d", s.state.nextWorkspaceName)
	}
	selectCreated, err := boolWithDefault(params, "select", true)
	if err != nil {
		resp := errorResponse(nil, "invalid_params", "select must be a boolean")
		return nil, &resp
	}

	w := s.state.createWorkspaceLocked(name)
	if selectCreated {
		s.state.focusedWorkspace = w.ID
	}

	p := w.Panes[w.FocusedPaneID]
	sf := p.Surfaces[p.FocusedSurfaceID]
	return map[string]any{
		"workspace_id": w.ID,
		"name":         w.Name,
		"pane_id":      p.ID,
		"surface_id":   sf.ID,
		"selected":     selectCreated,
	}, nil
}

func (s *rpcServer) workspaceSelect(params map[string]any) (map[string]any, *rpcResponse) {
	workspaceID, err := s.state.resolveWorkspaceIDLocked(params, false)
	if err != nil {
		resp := errorResponse(nil, err.code, err.message)
		return nil, &resp
	}
	s.state.focusedWorkspace = workspaceID
	w := s.state.workspaces[workspaceID]
	return map[string]any{"workspace_id": w.ID, "name": w.Name}, nil
}

func (s *rpcServer) workspaceCurrent() (map[string]any, *rpcResponse) {
	w, ok := s.state.currentWorkspaceLocked()
	if !ok {
		resp := errorResponse(nil, "not_found", "no active workspace")
		return nil, &resp
	}
	return map[string]any{"workspace_id": w.ID, "name": w.Name}, nil
}

func (s *rpcServer) workspaceClose(params map[string]any) (map[string]any, *rpcResponse) {
	workspaceID, err := s.state.resolveWorkspaceIDLocked(params, true)
	if err != nil {
		resp := errorResponse(nil, err.code, err.message)
		return nil, &resp
	}
	if len(s.state.workspaceOrder) <= 1 {
		resp := errorResponse(nil, "not_supported", "cannot close the last workspace")
		return nil, &resp
	}
	if !s.state.deleteWorkspaceLocked(workspaceID) {
		resp := errorResponse(nil, "not_found", "workspace not found")
		return nil, &resp
	}
	if s.state.focusedWorkspace == workspaceID {
		s.state.focusedWorkspace = s.state.workspaceOrder[0]
	}
	return map[string]any{"closed_workspace_id": workspaceID, "focused_workspace_id": s.state.focusedWorkspace}, nil
}

func (s *rpcServer) paneList(params map[string]any) (map[string]any, *rpcResponse) {
	workspaceID, err := s.state.resolveWorkspaceIDLocked(params, true)
	if err != nil {
		resp := errorResponse(nil, err.code, err.message)
		return nil, &resp
	}
	w := s.state.workspaces[workspaceID]
	items := make([]map[string]any, 0, len(w.PaneOrder))
	for idx, paneID := range w.PaneOrder {
		p := w.Panes[paneID]
		items = append(items, map[string]any{
			"index":              idx + 1,
			"pane_id":            p.ID,
			"surface_count":      len(p.SurfaceOrder),
			"focused_surface_id": p.FocusedSurfaceID,
			"is_focused_pane":    p.ID == w.FocusedPaneID,
		})
	}
	return map[string]any{"workspace_id": workspaceID, "panes": items}, nil
}

func (s *rpcServer) paneFocus(params map[string]any) (map[string]any, *rpcResponse) {
	workspaceID, paneID, err := s.state.resolvePaneIDLocked(params, true)
	if err != nil {
		resp := errorResponse(nil, err.code, err.message)
		return nil, &resp
	}
	w := s.state.workspaces[workspaceID]
	w.FocusedPaneID = paneID
	s.state.focusedWorkspace = workspaceID
	return map[string]any{"workspace_id": workspaceID, "pane_id": paneID}, nil
}

func (s *rpcServer) paneSurfaces(params map[string]any) (map[string]any, *rpcResponse) {
	workspaceID, paneID, err := s.state.resolvePaneIDLocked(params, true)
	if err != nil {
		resp := errorResponse(nil, err.code, err.message)
		return nil, &resp
	}
	w := s.state.workspaces[workspaceID]
	p := w.Panes[paneID]
	items := make([]map[string]any, 0, len(p.SurfaceOrder))
	for idx, surfaceID := range p.SurfaceOrder {
		sf := p.Surfaces[surfaceID]
		items = append(items, map[string]any{
			"index":              idx + 1,
			"surface_id":         sf.ID,
			"type":               sf.Type,
			"healthy":            sf.Healthy,
			"is_focused_surface": sf.ID == p.FocusedSurfaceID,
			"last_refresh_utc":   formatTimeOrEmpty(sf.LastRefreshAt),
			"last_input_kind":    sf.LastInputKind,
		})
	}
	return map[string]any{"workspace_id": workspaceID, "pane_id": paneID, "surfaces": items}, nil
}

func (s *rpcServer) paneCreate(params map[string]any) (map[string]any, *rpcResponse) {
	workspaceID, err := s.state.resolveWorkspaceIDLocked(params, true)
	if err != nil {
		resp := errorResponse(nil, err.code, err.message)
		return nil, &resp
	}
	focusCreated, focusErr := boolWithDefault(params, "focus", true)
	if focusErr != nil {
		resp := errorResponse(nil, "invalid_params", "focus must be a boolean")
		return nil, &resp
	}

	w := s.state.workspaces[workspaceID]
	p := s.state.createPaneLocked(w)
	if focusCreated {
		w.FocusedPaneID = p.ID
		s.state.focusedWorkspace = workspaceID
	}
	return map[string]any{
		"workspace_id": workspaceID,
		"pane_id":      p.ID,
		"surface_id":   p.FocusedSurfaceID,
		"focused":      focusCreated,
	}, nil
}

func (s *rpcServer) surfaceList(params map[string]any) (map[string]any, *rpcResponse) {
	workspaceID, paneID, err := s.state.resolvePaneIDLocked(params, true)
	if err != nil {
		resp := errorResponse(nil, err.code, err.message)
		return nil, &resp
	}
	return s.paneSurfaces(map[string]any{"workspace_id": workspaceID, "pane_id": paneID})
}

func (s *rpcServer) surfaceFocus(params map[string]any) (map[string]any, *rpcResponse) {
	workspaceID, paneID, surfaceID, err := s.state.resolveSurfaceIDLocked(params, true)
	if err != nil {
		resp := errorResponse(nil, err.code, err.message)
		return nil, &resp
	}
	w := s.state.workspaces[workspaceID]
	p := w.Panes[paneID]
	p.FocusedSurfaceID = surfaceID
	w.FocusedPaneID = paneID
	s.state.focusedWorkspace = workspaceID
	return map[string]any{"workspace_id": workspaceID, "pane_id": paneID, "surface_id": surfaceID}, nil
}

func (s *rpcServer) surfaceCreate(params map[string]any) (map[string]any, *rpcResponse) {
	workspaceID, paneID, err := s.state.resolvePaneIDLocked(params, true)
	if err != nil {
		resp := errorResponse(nil, err.code, err.message)
		return nil, &resp
	}
	typeName, _ := firstString(params, "type")
	if strings.TrimSpace(typeName) == "" {
		typeName = "terminal"
	}
	focusCreated, focusErr := boolWithDefault(params, "focus", true)
	if focusErr != nil {
		resp := errorResponse(nil, "invalid_params", "focus must be a boolean")
		return nil, &resp
	}
	w := s.state.workspaces[workspaceID]
	p := w.Panes[paneID]
	sf := s.state.createSurfaceLocked(p, typeName)
	if focusCreated {
		p.FocusedSurfaceID = sf.ID
		w.FocusedPaneID = paneID
		s.state.focusedWorkspace = workspaceID
	}
	return map[string]any{
		"workspace_id": workspaceID,
		"pane_id":      paneID,
		"surface_id":   sf.ID,
		"type":         sf.Type,
		"focused":      focusCreated,
	}, nil
}

func (s *rpcServer) surfaceSplit(params map[string]any) (map[string]any, *rpcResponse) {
	workspaceID, paneID, sourceSurfaceID, err := s.state.resolveSurfaceIDLocked(params, true)
	if err != nil {
		resp := errorResponse(nil, err.code, err.message)
		return nil, &resp
	}
	direction, _ := firstString(params, "direction")
	if strings.TrimSpace(direction) == "" {
		direction = "right"
	}
	w := s.state.workspaces[workspaceID]
	p := w.Panes[paneID]
	source := p.Surfaces[sourceSurfaceID]
	created := s.state.createSurfaceLocked(p, source.Type)
	p.FocusedSurfaceID = created.ID
	w.FocusedPaneID = paneID
	s.state.focusedWorkspace = workspaceID
	return map[string]any{
		"workspace_id":       workspaceID,
		"pane_id":            paneID,
		"source_surface_id":  sourceSurfaceID,
		"created_surface_id": created.ID,
		"direction":          direction,
	}, nil
}

func (s *rpcServer) surfaceClose(params map[string]any) (map[string]any, *rpcResponse) {
	workspaceID, paneID, surfaceID, err := s.state.resolveSurfaceIDLocked(params, true)
	if err != nil {
		resp := errorResponse(nil, err.code, err.message)
		return nil, &resp
	}
	w := s.state.workspaces[workspaceID]
	p := w.Panes[paneID]
	if len(p.SurfaceOrder) <= 1 {
		resp := errorResponse(nil, "not_supported", "cannot close the last surface in a pane")
		return nil, &resp
	}
	if !deleteSurfaceFromPane(p, surfaceID) {
		resp := errorResponse(nil, "not_found", "surface not found")
		return nil, &resp
	}
	if p.FocusedSurfaceID == surfaceID {
		p.FocusedSurfaceID = p.SurfaceOrder[0]
	}
	return map[string]any{
		"workspace_id":       workspaceID,
		"pane_id":            paneID,
		"closed_surface_id":  surfaceID,
		"focused_surface_id": p.FocusedSurfaceID,
	}, nil
}

func (s *rpcServer) surfaceSendText(params map[string]any) (map[string]any, *rpcResponse) {
	workspaceID, paneID, surfaceID, err := s.state.resolveSurfaceIDLocked(params, true)
	if err != nil {
		resp := errorResponse(nil, err.code, err.message)
		return nil, &resp
	}
	text, ok := firstString(params, "text")
	if !ok {
		resp := errorResponse(nil, "invalid_params", "text is required")
		return nil, &resp
	}
	sf := s.state.workspaces[workspaceID].Panes[paneID].Surfaces[surfaceID]
	sf.LastInputKind = "text"
	sf.LastInput = text
	return map[string]any{"surface_id": surfaceID, "accepted": true, "bytes": len(text)}, nil
}

func (s *rpcServer) surfaceSendKey(params map[string]any) (map[string]any, *rpcResponse) {
	workspaceID, paneID, surfaceID, err := s.state.resolveSurfaceIDLocked(params, true)
	if err != nil {
		resp := errorResponse(nil, err.code, err.message)
		return nil, &resp
	}
	key, ok := firstString(params, "key")
	if !ok {
		resp := errorResponse(nil, "invalid_params", "key is required")
		return nil, &resp
	}
	sf := s.state.workspaces[workspaceID].Panes[paneID].Surfaces[surfaceID]
	sf.LastInputKind = "key"
	sf.LastInput = key
	return map[string]any{"surface_id": surfaceID, "accepted": true, "key": key}, nil
}

func (s *rpcServer) surfaceRefresh(params map[string]any) (map[string]any, *rpcResponse) {
	workspaceID, paneID, surfaceID, err := s.state.resolveSurfaceIDLocked(params, true)
	if err != nil {
		resp := errorResponse(nil, err.code, err.message)
		return nil, &resp
	}
	sf := s.state.workspaces[workspaceID].Panes[paneID].Surfaces[surfaceID]
	now := time.Now().UTC()
	sf.LastRefreshAt = now
	return map[string]any{"surface_id": surfaceID, "refreshed_utc": now.Format(time.RFC3339Nano)}, nil
}

func (s *rpcServer) surfaceHealth(params map[string]any) (map[string]any, *rpcResponse) {
	workspaceID, paneID, surfaceID, err := s.state.resolveSurfaceIDLocked(params, true)
	if err != nil {
		resp := errorResponse(nil, err.code, err.message)
		return nil, &resp
	}
	sf := s.state.workspaces[workspaceID].Panes[paneID].Surfaces[surfaceID]
	return map[string]any{
		"surface_id":       sf.ID,
		"healthy":          sf.Healthy,
		"type":             sf.Type,
		"last_refresh_utc": formatTimeOrEmpty(sf.LastRefreshAt),
		"last_input_kind":  sf.LastInputKind,
	}, nil
}

type resolveError struct {
	code    string
	message string
}

func (s *headlessState) createWorkspaceLocked(name string) *headlessWorkspace {
	workspaceID := mustUUID()
	w := &headlessWorkspace{
		ID:            workspaceID,
		Name:          name,
		PaneOrder:     []string{},
		Panes:         map[string]*headlessPane{},
		FocusedPaneID: "",
	}
	p := s.createPaneLocked(w)
	w.FocusedPaneID = p.ID
	s.workspaces[w.ID] = w
	s.workspaceOrder = append(s.workspaceOrder, w.ID)
	s.nextWorkspaceName++
	return w
}

func (s *headlessState) createPaneLocked(w *headlessWorkspace) *headlessPane {
	paneID := mustUUID()
	p := &headlessPane{
		ID:               paneID,
		SurfaceOrder:     []string{},
		Surfaces:         map[string]*headlessSurface{},
		FocusedSurfaceID: "",
	}
	sf := s.createSurfaceLocked(p, "terminal")
	p.FocusedSurfaceID = sf.ID
	w.Panes[p.ID] = p
	w.PaneOrder = append(w.PaneOrder, p.ID)
	return p
}

func (s *headlessState) createSurfaceLocked(p *headlessPane, surfaceType string) *headlessSurface {
	sf := &headlessSurface{
		ID:      mustUUID(),
		Type:    surfaceType,
		Healthy: true,
	}
	p.Surfaces[sf.ID] = sf
	p.SurfaceOrder = append(p.SurfaceOrder, sf.ID)
	if p.FocusedSurfaceID == "" {
		p.FocusedSurfaceID = sf.ID
	}
	return sf
}

func (s *headlessState) currentWorkspaceLocked() (*headlessWorkspace, bool) {
	if s.focusedWorkspace == "" {
		return nil, false
	}
	w, ok := s.workspaces[s.focusedWorkspace]
	return w, ok
}

func (s *headlessState) currentPaneLocked(w *headlessWorkspace) (*headlessPane, bool) {
	if w == nil || w.FocusedPaneID == "" {
		return nil, false
	}
	p, ok := w.Panes[w.FocusedPaneID]
	return p, ok
}

func (s *headlessState) currentSurfaceLocked(p *headlessPane) (*headlessSurface, bool) {
	if p == nil || p.FocusedSurfaceID == "" {
		return nil, false
	}
	sf, ok := p.Surfaces[p.FocusedSurfaceID]
	return sf, ok
}

func (s *headlessState) resolveWorkspaceIDLocked(params map[string]any, allowCurrent bool) (string, *resolveError) {
	if id, ok := firstString(params, "workspace_id", "tab_id"); ok {
		if _, exists := s.workspaces[id]; exists {
			return id, nil
		}
		return "", &resolveError{code: "not_found", message: "workspace not found"}
	}
	if idx, ok, err := firstIndex(params, "workspace_index", "tab_index", "tab"); err != nil {
		return "", &resolveError{code: "invalid_params", message: err.Error()}
	} else if ok {
		if idx < 1 || idx > len(s.workspaceOrder) {
			return "", &resolveError{code: "not_found", message: "workspace index out of range"}
		}
		return s.workspaceOrder[idx-1], nil
	}
	if allowCurrent {
		if w, ok := s.currentWorkspaceLocked(); ok {
			return w.ID, nil
		}
	}
	return "", &resolveError{code: "invalid_params", message: "workspace reference is required"}
}

func (s *headlessState) resolvePaneIDLocked(params map[string]any, allowCurrent bool) (workspaceID string, paneID string, err *resolveError) {
	workspaceID, wsErr := s.resolveWorkspaceIDLocked(params, allowCurrent)
	if wsErr != nil {
		return "", "", wsErr
	}
	w := s.workspaces[workspaceID]

	if id, ok := firstString(params, "pane_id"); ok {
		if _, exists := w.Panes[id]; exists {
			return workspaceID, id, nil
		}
		for wsID, other := range s.workspaces {
			if _, exists := other.Panes[id]; exists {
				return wsID, id, nil
			}
		}
		return "", "", &resolveError{code: "not_found", message: "pane not found"}
	}

	if idx, ok, idxErr := firstIndex(params, "pane_index"); idxErr != nil {
		return "", "", &resolveError{code: "invalid_params", message: idxErr.Error()}
	} else if ok {
		if idx < 1 || idx > len(w.PaneOrder) {
			return "", "", &resolveError{code: "not_found", message: "pane index out of range"}
		}
		return workspaceID, w.PaneOrder[idx-1], nil
	}

	if allowCurrent {
		if p, ok := s.currentPaneLocked(w); ok {
			return workspaceID, p.ID, nil
		}
	}
	return "", "", &resolveError{code: "invalid_params", message: "pane reference is required"}
}

func (s *headlessState) resolveSurfaceIDLocked(params map[string]any, allowCurrent bool) (workspaceID string, paneID string, surfaceID string, err *resolveError) {
	workspaceID, paneID, paneErr := s.resolvePaneIDLocked(params, allowCurrent)
	if paneErr != nil {
		return "", "", "", paneErr
	}
	w := s.workspaces[workspaceID]
	p := w.Panes[paneID]

	if id, ok := firstString(params, "surface_id", "panel_id"); ok {
		if _, exists := p.Surfaces[id]; exists {
			return workspaceID, paneID, id, nil
		}
		for wsID, ws := range s.workspaces {
			for pnID, pn := range ws.Panes {
				if _, exists := pn.Surfaces[id]; exists {
					return wsID, pnID, id, nil
				}
			}
		}
		return "", "", "", &resolveError{code: "not_found", message: "surface not found"}
	}

	if idx, ok, idxErr := firstIndex(params, "surface_index", "panel_index"); idxErr != nil {
		return "", "", "", &resolveError{code: "invalid_params", message: idxErr.Error()}
	} else if ok {
		if idx < 1 || idx > len(p.SurfaceOrder) {
			return "", "", "", &resolveError{code: "not_found", message: "surface index out of range"}
		}
		return workspaceID, paneID, p.SurfaceOrder[idx-1], nil
	}

	if allowCurrent {
		if sf, ok := s.currentSurfaceLocked(p); ok {
			return workspaceID, paneID, sf.ID, nil
		}
	}
	return "", "", "", &resolveError{code: "invalid_params", message: "surface reference is required"}
}

func (s *headlessState) deleteWorkspaceLocked(workspaceID string) bool {
	if _, exists := s.workspaces[workspaceID]; !exists {
		return false
	}
	delete(s.workspaces, workspaceID)
	for idx, id := range s.workspaceOrder {
		if id == workspaceID {
			s.workspaceOrder = append(s.workspaceOrder[:idx], s.workspaceOrder[idx+1:]...)
			break
		}
	}
	return true
}

func countWorkspaceSurfaces(w *headlessWorkspace) int {
	total := 0
	for _, paneID := range w.PaneOrder {
		p := w.Panes[paneID]
		total += len(p.SurfaceOrder)
	}
	return total
}

func deleteSurfaceFromPane(p *headlessPane, surfaceID string) bool {
	if _, exists := p.Surfaces[surfaceID]; !exists {
		return false
	}
	delete(p.Surfaces, surfaceID)
	for idx, id := range p.SurfaceOrder {
		if id == surfaceID {
			p.SurfaceOrder = append(p.SurfaceOrder[:idx], p.SurfaceOrder[idx+1:]...)
			break
		}
	}
	return true
}

func formatTimeOrEmpty(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339Nano)
}

func firstString(params map[string]any, keys ...string) (string, bool) {
	for _, key := range keys {
		value, exists := params[key]
		if !exists {
			continue
		}
		if asString, ok := value.(string); ok {
			trimmed := strings.TrimSpace(asString)
			if trimmed == "" {
				continue
			}
			return trimmed, true
		}
	}
	return "", false
}

func firstIndex(params map[string]any, keys ...string) (int, bool, error) {
	for _, key := range keys {
		value, exists := params[key]
		if !exists {
			continue
		}
		idx, err := intFromAny(value)
		if err != nil {
			return 0, false, fmt.Errorf("%s must be an integer", key)
		}
		return idx, true, nil
	}
	return 0, false, nil
}

func boolWithDefault(params map[string]any, key string, defaultValue bool) (bool, error) {
	value, exists := params[key]
	if !exists {
		return defaultValue, nil
	}
	asBool, ok := value.(bool)
	if !ok {
		return false, errors.New("not a boolean")
	}
	return asBool, nil
}

func intFromAny(value any) (int, error) {
	switch typed := value.(type) {
	case int:
		return typed, nil
	case int32:
		return int(typed), nil
	case int64:
		return int(typed), nil
	case float64:
		if float64(int(typed)) != typed {
			return 0, errors.New("fractional number")
		}
		return int(typed), nil
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(typed))
		if err != nil {
			return 0, err
		}
		return parsed, nil
	default:
		return 0, errors.New("unsupported type")
	}
}

func mustUUID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16],
	)
}
