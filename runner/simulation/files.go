package simulation

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/AlonaBot/agent-evals/runner/schema"
)

func fileURL(id string) string { return "https://files.invalid/" + url.PathEscape(id) }

func (p *Platform) find(id string) int {
	return slices.IndexFunc(p.files, func(f schema.File) bool { return f.ID == id })
}

func (p *Platform) folder(id string) bool { i := p.find(id); return i >= 0 && p.files[i].Folder }

func (p *Platform) insert(f schema.File) string {
	for {
		p.sequence++
		f.ID = fmt.Sprintf("item-%d", p.sequence)
		if p.find(f.ID) < 0 {
			break
		}
	}
	p.files = append(p.files, f)
	return f.ID
}

// Upload 只接受本地合成文件。普通文件消息和目录上传由调用方分别记录。
func (p *Platform) Upload(parent, name, fixture string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !slices.Contains(p.scenario.Capabilities, "upload_group_file") {
		return "", ErrUnsupported
	}
	if parent != "" && !p.folder(parent) {
		return "", fmt.Errorf("unknown folder %q", parent)
	}
	if _, err := p.read(fixture); err != nil {
		return "", err
	}
	return p.insert(schema.File{Name: name, Parent: parent, Fixture: fixture}), nil
}

func (p *Platform) fileAction(name string, q request) (json.RawMessage, error) {
	switch name {
	case "get_group_file_system_info":
		var n, used int
		for _, f := range p.files {
			if !f.Folder {
				b, err := p.read(f.Fixture)
				if err != nil {
					return nil, err
				}
				n++
				used += len(b)
			}
		}
		return json.Marshal(map[string]int{"file_count": n, "limit_count": 10000, "used_space": used, "total_space": 10 << 30})
	case "get_group_root_files", "get_group_files_by_folder":
		if name == "get_group_root_files" {
			q.Folder = ""
		} else if !p.folder(q.Folder) {
			return nil, fmt.Errorf("unknown folder %q", q.Folder)
		}
		if q.FileCount < 0 {
			return nil, errors.New("negative file_count")
		}
		files, folders := []map[string]any{}, []map[string]any{}
		for _, f := range p.files {
			if f.Parent != q.Folder {
				continue
			}
			if q.FileCount > 0 && len(files)+len(folders) >= q.FileCount {
				break
			}
			if f.Folder {
				count := 0
				for _, child := range p.files {
					if child.Parent == f.ID && !child.Folder {
						count++
					}
				}
				folders = append(folders, map[string]any{"group_id": number(p.scenario.Group), "folder_id": f.ID, "folder_name": f.Name, "total_file_count": count})
			} else {
				b, err := p.read(f.Fixture)
				if err != nil {
					return nil, err
				}
				files = append(files, map[string]any{"group_id": number(p.scenario.Group), "file_id": f.ID, "file_name": f.Name, "busid": 102, "file_size": len(b)})
			}
		}
		return json.Marshal(map[string]any{"files": files, "folders": folders})
	case "create_group_file_folder":
		if strings.TrimSpace(q.Name) == "" {
			return nil, errors.New("empty folder name")
		}
		id := p.insert(schema.File{Name: q.Name, Folder: true})
		return json.Marshal(map[string]any{"result": map[string]any{"retCode": 0, "retMsg": "success"}, "groupItem": map[string]any{"folderInfo": map[string]string{"folderId": id, "folderName": q.Name}}})
	case "delete_group_folder":
		if !p.folder(q.Folder) {
			return nil, fmt.Errorf("unknown folder %q", q.Folder)
		}
		if slices.ContainsFunc(p.files, func(f schema.File) bool { return f.Parent == q.Folder }) {
			return nil, errors.New("folder not empty")
		}
		i := p.find(q.Folder)
		p.files = slices.Delete(p.files, i, i+1)
	case "delete_group_file", "get_group_file_url":
		i := p.find(q.File)
		if i < 0 || p.files[i].Folder {
			return nil, fmt.Errorf("unknown file %q", q.File)
		}
		if name == "get_group_file_url" {
			return json.Marshal(map[string]string{"url": fileURL(q.File)})
		}
		p.files = slices.Delete(p.files, i, i+1)
	default:
		return nil, ErrUnsupported
	}
	return json.RawMessage("null"), nil
}
