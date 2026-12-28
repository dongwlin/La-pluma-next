package legacy

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func (im *Importer) assignSequences(runs []migratedRun) error {
	sorted := make([]migratedRun, len(runs))
	copy(sorted, runs)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].CreatedAtMs != sorted[j].CreatedAtMs {
			return sorted[i].CreatedAtMs < sorted[j].CreatedAtMs
		}
		if sorted[i].RunID != sorted[j].RunID {
			return sorted[i].RunID < sorted[j].RunID
		}
		return sorted[i].SourceIndex < sorted[j].SourceIndex
	})
	used := map[int64]string{}
	maxUsed := int64(0)
	newValues := map[string]int64{}
	for _, run := range sorted {
		if _, conflict := used[run.OldSequence]; !conflict && run.OldSequence > 0 {
			used[run.OldSequence] = run.RunID
			newValues[run.RunID] = run.OldSequence
			if run.OldSequence > maxUsed {
				maxUsed = run.OldSequence
			}
		}
	}
	for _, run := range sorted {
		if _, assigned := newValues[run.RunID]; assigned {
			continue
		}
		maxUsed++
		for {
			if _, taken := used[maxUsed]; !taken {
				break
			}
			maxUsed++
		}
		used[maxUsed] = run.RunID
		newValues[run.RunID] = maxUsed
		im.Report.IDMappings.Sequences[run.RunID] = itoaSmall(int(run.OldSequence)) + "->" + itoaSmall(int(maxUsed))
		im.Report.Conflict(Conflict{
			Kind: "sequence", Kept: run.RunID, Dropped: itoaSmall(int(run.OldSequence)),
			Reason: "sequence conflict renumbered",
		})
	}
	for i := range runs {
		runs[i].NewSequence = newValues[runs[i].RunID]
	}
	return nil
}

func (im *Importer) assignTerminalSequences(runs []migratedRun) error {
	order := make([]int, len(runs))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		left, right := runs[order[a]], runs[order[b]]
		if left.OldSequence != right.OldSequence {
			return left.OldSequence < right.OldSequence
		}
		return left.RunID < right.RunID
	})
	used := map[int64]string{}
	maxUsed := int64(0)
	assigned := map[string]int64{}
	for _, index := range order {
		run := runs[index]
		if !run.OldTerminal || run.OldTerminalSeq == nil {
			continue
		}
		value := *run.OldTerminalSeq
		if _, conflict := used[value]; conflict || value <= 0 {
			continue
		}
		used[value] = run.RunID
		assigned[run.RunID] = value
		if value > maxUsed {
			maxUsed = value
		}
	}
	for _, index := range order {
		run := runs[index]
		if _, ok := assigned[run.RunID]; ok {
			continue
		}
		maxUsed++
		for {
			if _, taken := used[maxUsed]; !taken {
				break
			}
			maxUsed++
		}
		used[maxUsed] = run.RunID
		assigned[run.RunID] = maxUsed
		previous := "null"
		if run.OldTerminalSeq != nil {
			previous = itoaSmall(int(*run.OldTerminalSeq))
		}
		im.Report.IDMappings.TerminalSequences[run.RunID] = previous + "->" + itoaSmall(int(maxUsed))
		if run.OldTerminalSeq != nil {
			im.Report.Conflict(Conflict{
				Kind: "terminalSequence", Kept: run.RunID, Dropped: previous,
				Reason: "terminalSequence conflict renumbered",
			})
		}
	}
	for i := range runs {
		runs[i].NewTerminalSeq = assigned[runs[i].RunID]
	}
	return nil
}

func (im *Importer) writeExternalResult(runID string, payload []byte) (string, error) {
	dir := im.Paths.ResultsDir
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	var buf bytes.Buffer
	writer := gzip.NewWriter(&buf)
	if _, err := writer.Write(payload); err != nil {
		return "", err
	}
	if err := writer.Close(); err != nil {
		return "", err
	}
	compressed := buf.Bytes()
	name := runID + ".json.gz"
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, compressed, 0o600); err != nil {
		return "", err
	}
	sum := sha256.Sum256(compressed)
	ref := map[string]any{
		"path": "results/" + name, "bytes": len(compressed),
		"sha256": hex.EncodeToString(sum[:]),
	}
	data, err := canonicalBytes(ref)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func normalizeLegacyDeviceKey(address string) string {
	normalized := strings.ToLower(strings.TrimSpace(address))
	if normalized == "" {
		return ""
	}
	var builder strings.Builder
	previousDash := false
	for _, ch := range normalized {
		if (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') {
			builder.WriteRune(ch)
			previousDash = false
		} else if !previousDash {
			builder.WriteByte('-')
			previousDash = true
		}
	}
	readable := strings.Trim(builder.String(), "-")
	if len(readable) > 48 {
		readable = readable[:48]
	}
	if readable == "" {
		readable = "device"
	}
	sum := sha256.Sum256([]byte(normalized))
	digest := hex.EncodeToString(sum[:])[:12]
	return readable + "-" + digest
}
