package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
)

type liveProjectModel struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Thinking string `json:"thinking,omitempty"`
}

type liveProjectModelOffer struct {
	Provider string   `json:"provider"`
	Model    string   `json:"model"`
	Thinking []string `json:"thinking"`
}

func liveProjectModelKey(provider, model string) string { return provider + "\x00" + model }

type liveProjectForm struct {
	project     liveProject // The exact revision and profile opened for editing.
	loading     bool
	picking     bool
	root        string // The only editable root, populated exclusively by project.pickRoot.
	rootEdit    bool
	name        *ui.Signal[string]
	botName     *ui.Signal[string]
	desc        *ui.Signal[string]
	avatar      *ui.Signal[string]
	model       *ui.Signal[string]
	thinking    *ui.Signal[string]
	modelRev    int64
	modelBase   *liveProjectModel
	modelReady  bool
	profileSave liveProjectSave
	modelSave   liveProjectSave
	catalog     []liveProjectModelOffer
}

// openLiveProjectEditor is the real sidebar hook. Empty ID creates; an ID
// loads the service snapshot before showing an editable form.
func openLiveProjectEditor(a *App, projectID string) {
	lc := liveFor(a)
	if lc == nil {
		return
	}
	st := liveProjectsStateOf(a, lc)
	if st.startProjectForm(projectID) {
		a.GoTo(12)
	}
}

func (st *liveProjectsState) startProjectForm(id string) bool {
	f := &liveProjectForm{
		project:    liveProject{ID: id},
		loading:    id != "",
		name:       ui.NewSignal(""),
		botName:    ui.NewSignal(""),
		desc:       ui.NewSignal(""),
		avatar:     ui.NewSignal(p12AvatarEng),
		model:      ui.NewSignal(""),
		thinking:   ui.NewSignal(""),
		modelReady: id == "",
	}
	st.mu.Lock()
	if st.submitting || (st.form != nil && st.form.picking) {
		st.mu.Unlock()
		return false
	}
	st.form = f
	st.errMsg = ""
	st.mu.Unlock()
	st.bump()
	if id != "" {
		st.lc.Call("project.get", id, struct{}{}, "", func(raw json.RawMessage, err error) {
			if !st.isCurrentForm(f) {
				return
			}
			var p liveProject
			if err == nil && (json.Unmarshal(raw, &p) != nil || p.ID != id || p.Revision < 1) {
				err = fmt.Errorf("项目记录无效")
			}
			f.loading = false
			if err != nil {
				st.setError("无法读取项目：" + formatLiveError(err))
				return
			}
			st.setFormProject(f, p)
			st.upsertProject(p)
		})
		st.loadFormModel(f, id, 0)
	}
	st.lc.Call("model.catalog", "", struct{}{}, "", func(raw json.RawMessage, err error) {
		if st.isCurrentForm(f) && err == nil && json.Unmarshal(raw, &f.catalog) == nil {
			st.bump()
		}
	})
	return true
}

func (st *liveProjectsState) isCurrentForm(f *liveProjectForm) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.form == f
}

func (st *liveProjectsState) loadFormModel(f *liveProjectForm, projectID string, after int64) {
	st.lc.Call("model.list", projectID, map[string]any{"limit": 100, "after": after}, "", func(raw json.RawMessage, err error) {
		if !st.isCurrentForm(f) || err != nil {
			return // Profile edits can continue without touching model settings.
		}
		var res struct {
			Items []struct {
				Role      string            `json:"role"`
				SessionID *string           `json:"sessionId"`
				Revision  int64             `json:"revision"`
				Model     *liveProjectModel `json:"model"`
			} `json:"items"`
			Next *int64 `json:"next"`
		}
		if json.Unmarshal(raw, &res) != nil {
			return
		}
		for _, row := range res.Items {
			if row.Role != "main" || row.SessionID != nil {
				continue
			}
			f.modelBase = row.Model
			f.modelRev = row.Revision
			if m := row.Model; m != nil {
				f.model.Set(liveProjectModelKey(m.Provider, m.Model))
				f.thinking.Set(m.Thinking)
			}
			break
		}
		if f.modelRev == 0 && res.Next != nil {
			if *res.Next > after {
				st.loadFormModel(f, projectID, *res.Next)
			}
			return
		}
		f.modelReady = true
		st.bump()
	})
}

func (st *liveProjectsState) setFormProject(f *liveProjectForm, p liveProject) {
	f.project = p
	f.root = ""
	if len(p.Roots) != 0 {
		f.root = p.Roots[0]
	}
	f.rootEdit = false
	f.name.Set(p.Name)
	f.botName.Set(p.BotName)
	f.desc.Set(p.Description)
	f.avatar.Set(p12NormalizeAvatar(p.Avatar))
}

func (st *liveProjectsState) cancelForm() {
	st.mu.Lock()
	if st.submitting {
		st.mu.Unlock()
		return
	}
	st.form = nil
	st.errMsg = ""
	st.mu.Unlock()
	st.bump()
}

func (st *liveProjectsState) pickFormRoot(f *liveProjectForm) {
	st.mu.Lock()
	if st.form != f || f.picking || st.submitting || st.pickingRoot {
		st.mu.Unlock()
		return
	}
	st.pickingRoot = true
	f.picking = true
	st.errMsg = ""
	st.mu.Unlock()
	st.bump()
	st.lc.Call("project.pickRoot", "", struct{}{}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		st.pickingRoot = false
		current := st.form == f
		st.mu.Unlock()
		f.picking = false
		if !current {
			st.bump()
			return
		}
		var res struct {
			Path *string `json:"path"`
		}
		if err == nil && json.Unmarshal(raw, &res) != nil {
			err = fmt.Errorf("未能读取所选目录")
		}
		if err != nil {
			st.setError("无法选择目录：" + formatLiveError(err))
			return
		}
		if res.Path != nil && *res.Path != "" {
			// Replacing the primary directory must not discard other existing roots.
			if len(f.project.Roots) > 1 && slices.Contains(f.project.Roots[1:], *res.Path) {
				st.setError("该目录已用于此项目")
				return
			}
			f.root = *res.Path
			// Selecting the same directory can renew its service-side authorization.
			f.rootEdit = true
		}
		st.bump()
	})
}

func (f *liveProjectForm) projectChanges() (map[string]any, string) {
	name, bot := strings.TrimSpace(f.name.Peek()), strings.TrimSpace(f.botName.Peek())
	desc, avatar := strings.TrimSpace(f.desc.Peek()), f.avatar.Peek()
	if name == "" || bot == "" {
		return nil, "请填写 Bot 名称和项目名称"
	}
	p := f.project
	creating := p.ID == ""
	changes := map[string]any{}
	if creating || name != p.Name {
		changes["name"] = name
	}
	if creating || bot != p.BotName {
		changes["botName"] = bot
	}
	if desc != p.Description {
		changes["description"] = desc
	}
	if creating || avatar != p12NormalizeAvatar(p.Avatar) {
		changes["avatar"] = avatar
	}
	// Only a picker receipt changes roots. A new project without one uses the service default.
	if f.rootEdit {
		roots := []string{f.root}
		if len(p.Roots) > 1 {
			roots = append(roots, p.Roots[1:]...)
		}
		changes["roots"] = roots
	}
	return changes, ""
}

func (f *liveProjectForm) wantedModel() (*liveProjectModel, bool, string) {
	if !f.modelReady {
		return nil, false, ""
	}
	key, thinking := f.model.Peek(), f.thinking.Peek()
	if key == "" {
		return nil, f.modelBase != nil, ""
	}
	if base := f.modelBase; base != nil && key == liveProjectModelKey(base.Provider, base.Model) && thinking == base.Thinking {
		return base, false, ""
	}
	for _, offer := range f.catalog {
		if key == liveProjectModelKey(offer.Provider, offer.Model) && (thinking == "" || slices.Contains(offer.Thinking, thinking)) {
			return &liveProjectModel{Provider: offer.Provider, Model: offer.Model, Thinking: thinking}, true, ""
		}
	}
	return nil, false, "请选择可用的模型和推理强度"
}

func (st *liveProjectsState) submitForm() {
	st.mu.Lock()
	f := st.form
	if f == nil || f.loading || f.picking || st.submitting || (f.project.ID != "" && f.project.Revision < 1) {
		st.mu.Unlock()
		return
	}
	st.mu.Unlock()
	changes, msg := f.projectChanges()
	if msg != "" {
		st.setError(msg)
		return
	}
	model, setModel, msg := f.wantedModel()
	if msg != "" {
		st.setError(msg)
		return
	}

	st.mu.Lock()
	st.submitting = true
	st.errMsg = ""
	st.mu.Unlock()
	st.bump()

	if len(changes) == 0 {
		st.saveFormModel(f, model, setModel)
		return
	}
	method, failure := "project.create", "创建项目失败："
	var payload any = changes
	if f.project.ID != "" {
		method, failure = "project.update", "保存项目失败："
		payload = map[string]any{"revision": f.project.Revision, "changes": changes}
	}
	st.lc.Call(method, f.project.ID, payload, st.formRequestKey(&f.profileSave, payload), func(raw json.RawMessage, err error) {
		var p liveProject
		if err == nil && (json.Unmarshal(raw, &p) != nil || p.ID == "" || p.Revision < 1 || (f.project.ID != "" && p.ID != f.project.ID)) {
			err = fmt.Errorf("项目记录无效")
		}
		if err != nil {
			st.finishFormSave(f, failure+formatLiveError(err))
			return
		}
		f.profileSave = liveProjectSave{}
		st.setFormProject(f, p)
		st.upsertProject(p)
		st.saveFormModel(f, model, setModel)
	})
}

type liveProjectSave struct{ payload, key string }

func (st *liveProjectsState) formRequestKey(save *liveProjectSave, payload any) string {
	data, _ := json.Marshal(payload) // Only typed form values, maps, and strings.
	if save.key == "" || save.payload != string(data) {
		*save = liveProjectSave{string(data), st.lc.NewKey()}
	}
	return save.key
}

func (st *liveProjectsState) saveFormModel(f *liveProjectForm, model *liveProjectModel, changed bool) {
	if !changed {
		st.finishFormSave(f, "")
		return
	}
	params := map[string]any{"role": "main", "sessionId": nil, "revision": f.modelRev, "model": model}
	st.lc.Call("model.set", f.project.ID, params, st.formRequestKey(&f.modelSave, params), func(_ json.RawMessage, err error) {
		if err != nil {
			st.finishFormSave(f, "项目资料已保存。默认模型未保存："+formatLiveError(err))
			return
		}
		st.finishFormSave(f, "")
	})
}

func (st *liveProjectsState) finishFormSave(f *liveProjectForm, msg string) {
	st.mu.Lock()
	st.submitting = false
	st.errMsg = msg
	if msg == "" {
		st.form = nil
		st.selectedProjID = f.project.ID
	}
	st.mu.Unlock()
	st.bump()
	if msg == "" {
		st.loadProjectSessions(f.project.ID)
	}
}
