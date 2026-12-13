package service

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/Hhz0823/1s-ui/database"
)

// An annotation can refer to a temporarily offline remote path. Keep it separate
// from all routing settings. A manual relation is display-only, even if strong.
const topologyKey = "topologyOverlay."

var topologyMu sync.Mutex

type TopologyAnnotation struct {
	ID     string `json:"id"`
	From   string `json:"from,omitempty"`
	To     string `json:"to,omitempty"`
	Level  string `json:"level,omitempty"`
	Note   string `json:"note,omitempty"`
	Hidden bool   `json:"hidden,omitempty"`
}
type TopologyOverlay struct {
	Profile  string               `json:"profile"`
	Revision uint64               `json:"revision"`
	Items    []TopologyAnnotation `json:"items"`
}

func readTopologyOverlay(profile string) (*TopologyOverlay, error) {
	o := &TopologyOverlay{Profile: profile, Items: []TopologyAnnotation{}}
	setting, err := (&SettingService{}).getSetting(topologyKey + profile)
	if database.IsNotFound(err) {
		return o, nil
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal([]byte(setting.Value), o); err != nil {
		return nil, err
	}
	return o, nil
}

func (s *SettingService) SaveTopologyOverlay(o TopologyOverlay) (*TopologyOverlay, error) {
	topologyMu.Lock()
	defer topologyMu.Unlock()
	mode, err := s.GetControllerModeStatus()
	if err != nil {
		return nil, err
	}
	prior, err := readTopologyOverlay(mode.Profile)
	if err != nil {
		return nil, err
	}
	if mode.Profile != o.Profile || prior.Revision != o.Revision {
		return nil, errors.New("topology changed; refresh before saving")
	}
	if len(o.Items) > 1024 || o.Items == nil {
		return nil, errors.New("invalid topology annotations")
	}
	seen := map[string]bool{}
	for i := range o.Items {
		a := &o.Items[i]
		a.Note = strings.TrimSpace(a.Note)
		manual := strings.HasPrefix(a.ID, "manual:")
		if a.ID == "" || len(a.ID) > 1024 || seen[a.ID] || !slices.Contains([]string{"", "strong", "weak", "backup", "management", "custom"}, a.Level) || utf8.RuneCountInString(a.Note) > 500 {
			return nil, errors.New("invalid annotation id, level or note")
		}
		if manual {
			if a.From == "" || a.To == "" || a.From == a.To || a.Level == "" || a.ID != "manual:"+a.From+"→"+a.To {
				return nil, errors.New("invalid manual relation")
			}
		} else if a.From != "" || a.To != "" || !strings.HasSuffix(a.ID, "/1") && !strings.HasSuffix(a.ID, "/2") {
			return nil, errors.New("invalid edge annotation")
		}
		for _, id := range []string{a.ID, a.From, a.To} {
			if strings.IndexFunc(id, unicode.IsControl) >= 0 {
				return nil, errors.New("invalid topology identifier")
			}
		}
		for _, id := range []string{a.From, a.To} {
			if len(id) > 400 || strings.Contains(id, "→") || id == "external:" || strings.TrimSpace(id) != id {
				return nil, errors.New("invalid topology endpoint")
			}
		}
		seen[a.ID] = true
	}
	o.Revision++
	raw, err := json.Marshal(o)
	if err != nil {
		return nil, err
	}
	if len(raw) > 512<<10 {
		return nil, errors.New("topology annotations too large")
	}
	if err = s.saveSetting(topologyKey+o.Profile, string(raw)); err != nil {
		return nil, err
	}
	return &o, nil
}
