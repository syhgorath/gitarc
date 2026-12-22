package gitengine

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"gitarc/internal/model"
)

// CI kontrol ayrıntısı (SALT OKUNUR): "Detay" artık GitHub'a gitmez, adımlar ve günlük uygulamanın içinde gösterilir.
// Girdi bir kontrolün bağlantısıdır (.../actions/runs/<run>/job/<iş>); yalnızca SAYISAL kimlikler çıkarılır ve `gh run view`
// çağrılır (URL'nin kendisi hiçbir yere gitmez). Çalışan/bekleyen işin günlüğü henüz yoktur: bunu dürüstçe söyler.

const (
	checkDetailTimeout = 30 * time.Second
	checkLogMaxLines   = 400
	checkLogMaxBytes   = 40 * 1024
)

var reJobURLID = regexp.MustCompile(`/job/([0-9]+)`)

// CheckDetails: bir kontrolün adımlarını ve (bittiyse) günlüğünün sonunu döndürür.
func (m *Manager) CheckDetails(detailsURL string) (model.CheckDetail, error) {
	runID := extractActionsRunID(detailsURL)
	if runID == "" {
		return model.CheckDetail{}, fmt.Errorf("bu kontrol bir GitHub Actions işi değil (üçüncü taraf kontrol olabilir); ayrıntısı uygulama içinde gösterilemez")
	}
	jobID := ""
	if mm := reJobURLID.FindStringSubmatch(detailsURL); len(mm) == 2 {
		jobID = mm[1]
	}
	if live, ok := m.activeLiveRepo(); ok {
		ctx, cancel := context.WithTimeout(context.Background(), checkDetailTimeout)
		defer cancel()
		return checkDetailsLive(ctx, live.path, runID, jobID, detailsURL)
	}
	if m.NoProject() {
		return model.CheckDetail{}, fmt.Errorf("henüz açık bir proje yok")
	}
	return model.CheckDetail{Mode: "simulation", RunID: runID, JobID: jobID, Steps: []model.CheckStep{},
		Notes: []string{"Simülasyon: gerçek CI günlüğü yok."}}, nil
}

type ghRunJobs struct {
	Jobs []struct {
		DatabaseID int64  `json:"databaseId"`
		Name       string `json:"name"`
		Status     string `json:"status"`
		Conclusion string `json:"conclusion"`
		URL        string `json:"url"`
		Steps      []struct {
			Number     int    `json:"number"`
			Name       string `json:"name"`
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
		} `json:"steps"`
	} `json:"jobs"`
}

func checkDetailsLive(ctx context.Context, repoPath, runID, jobID, url string) (model.CheckDetail, error) {
	out := model.CheckDetail{Mode: "live", RunID: runID, JobID: jobID, URL: url, Steps: []model.CheckStep{}}
	txt, _, err := runGH(ctx, repoPath, "", "run", "view", runID, "--json", "jobs")
	if err != nil {
		return out, fmt.Errorf("kontrol ayrıntısı GitHub'dan okunamadı (gh): %s", firstLine(txt))
	}
	var parsed ghRunJobs
	if json.Unmarshal([]byte(txt), &parsed) != nil {
		return out, fmt.Errorf("kontrol ayrıntısı çözümlenemedi")
	}
	found := -1
	for i, j := range parsed.Jobs {
		if jobID != "" && fmt.Sprint(j.DatabaseID) == jobID {
			found = i
		}
	}
	if found < 0 {
		// İş kimliği yok ya da eşleşmedi: çalıştırmanın işlerini adım gibi listele.
		out.Notes = append(out.Notes, "Bu bağlantı tek bir işi göstermiyor; çalıştırmanın işleri listelendi.")
		for i, j := range parsed.Jobs {
			out.Steps = append(out.Steps, model.CheckStep{Number: i + 1, Name: j.Name, Status: strings.ToUpper(j.Status), Conclusion: strings.ToUpper(j.Conclusion)})
		}
		return out, nil
	}
	job := parsed.Jobs[found]
	out.Name, out.Status, out.Conclusion = job.Name, strings.ToUpper(job.Status), strings.ToUpper(job.Conclusion)
	for _, s := range job.Steps {
		out.Steps = append(out.Steps, model.CheckStep{Number: s.Number, Name: s.Name, Status: strings.ToUpper(s.Status), Conclusion: strings.ToUpper(s.Conclusion)})
	}
	if out.Status != "COMPLETED" {
		out.Notes = append(out.Notes, "İş henüz bitmedi; günlük bitince görünür.")
		return out, nil
	}
	logTxt, _, lerr := runGH(ctx, repoPath, "", "run", "view", runID, "--job", jobID, "--log")
	if lerr != nil || strings.TrimSpace(logTxt) == "" {
		out.Notes = append(out.Notes, "Günlük okunamadı (süresi dolmuş ya da yetki yok olabilir).")
		return out, nil
	}
	out.Log, out.LogTruncated = tailCheckLog(logTxt)
	return out, nil
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

var reLogTimestamp = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T[\d:.]+Z\s?`)

// tailCheckLog: `gh run view --log` satırlarını ("iş\tadım\tzaman metin") "adım: metin" biçimine indirir ve SONUNU tutar.
func tailCheckLog(raw string) (string, bool) {
	lines := strings.Split(strings.TrimRight(raw, "\n"), "\n")
	truncated := false
	if len(lines) > checkLogMaxLines {
		lines, truncated = lines[len(lines)-checkLogMaxLines:], true
	}
	clean := make([]string, 0, len(lines))
	for _, l := range lines {
		if f := strings.SplitN(l, "\t", 3); len(f) == 3 {
			l = f[1] + ": " + reLogTimestamp.ReplaceAllString(f[2], "")
		}
		clean = append(clean, l)
	}
	out := strings.Join(clean, "\n")
	if len(out) > checkLogMaxBytes {
		out, truncated = out[len(out)-checkLogMaxBytes:], true
		if i := strings.IndexByte(out, '\n'); i >= 0 {
			out = out[i+1:]
		}
	}
	return out, truncated
}
