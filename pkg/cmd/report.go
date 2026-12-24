package main

import (
	"bytes"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/praserx/messmaid/pkg/index"
	"github.com/urfave/cli/v2"
)

var flagReportOutput = &cli.StringFlag{
	Name:    "output",
	Aliases: []string{"o"},
	Usage:   "path for the generated HTML report",
	Value:   "messmaid-report.html",
}

var commandReport = cli.Command{
	Name:  "report",
	Usage: "write an HTML report for the latest completed scan",
	Flags: []cli.Flag{flagIndexFile, flagReportOutput, flagSimilarityScore, flagMinimumSize},
	Action: func(c *cli.Context) error {
		minSize, err := parseMinimumSize(c.String("min-size"))
		if err != nil {
			return fmt.Errorf("invalid --min-size: %w", err)
		}
		minScore := c.Int("similarity-score")
		if err := validateSimilarityScore(minScore); err != nil {
			return err
		}

		outputPath := c.String("output")
		if outputPath == "" {
			return fmt.Errorf("--output cannot be empty")
		}
		if samePathOrFile(c.String("index"), outputPath) {
			return fmt.Errorf("report output path must not be the same as the SQLite index")
		}

		idx, err := index.New(c.String("index"))
		if err != nil {
			return fmt.Errorf("cannot open index file: %w", err)
		}
		defer idx.Close()

		report, err := buildReportData(idx, minScore, minSize)
		if err != nil {
			return err
		}
		if err := writeHTMLReport(outputPath, report); err != nil {
			return fmt.Errorf("cannot write HTML report: %w", err)
		}
		fmt.Printf("Wrote HTML report to %s (%d findings from scan %d)\n", outputPath, report.FindingCount, report.ScanID)
		return nil
	},
}

type reportData struct {
	ScanID                    uint
	StartedAt                 string
	CompletedAt               string
	GeneratedAt               string
	Roots                     []string
	ScannedFiles              int64
	FindingCount              int
	AffectedFileCount         int
	PotentialReclaimBytes     int64
	PotentialReclaimFormatted string
	MinimumScore              int
	MinimumSize               string
	MaximumScoreBin           int
	ScoreBins                 []reportScoreBin
	CandidateFiles            []reportCandidate
	Groups                    []reportSimilarityGroup
	Findings                  []reportFinding
}

type reportScoreBin struct {
	Score int
	Count int
}

type reportFinding struct {
	Score              int
	NameMatchScore     int
	SizeMatchScore     int
	DurationMatchScore int
	HashMatchScore     int
	First              reportFile
	Second             reportFile
	PotentialReclaim   int64
	PotentialFormatted string
}

type reportFile struct {
	Path          string
	Size          int64
	Formatted     string
	RemoveCommand string
}

type reportCandidate struct {
	Path          string
	Size          int64
	Formatted     string
	BestScore     int
	FindingCount  int
	GroupNumber   int
	RemoveCommand string
}

type reportSimilarityGroup struct {
	Number                      int
	Files                       []reportCandidate
	Matches                     []reportFinding
	LargestFile                 reportCandidate
	SpaceBeyondLargestBytes     int64
	SpaceBeyondLargestFormatted string
}

func buildReportData(idx *index.Index, minimumScore int, minimumSize int64) (reportData, error) {
	run, err := idx.GetLatestCompletedScan()
	if err != nil {
		return reportData{}, fmt.Errorf("cannot build report: no completed scan found: %w", err)
	}

	roots, err := idx.GetScanRoots(run.ID)
	if err != nil {
		return reportData{}, err
	}
	rootPaths := make([]string, 0, len(roots))
	for _, root := range roots {
		rootPaths = append(rootPaths, root.Path)
	}

	fileCount, err := idx.GetScanFilesCount(run.ID)
	if err != nil {
		return reportData{}, err
	}
	findings, err := idx.ListScanFindings(run.ID)
	if err != nil {
		return reportData{}, err
	}

	completedAt := ""
	if run.CompletedAt != nil {
		completedAt = run.CompletedAt.Format(time.RFC1123)
	}
	report := reportData{
		ScanID:          run.ID,
		StartedAt:       run.StartedAt.Format(time.RFC1123),
		CompletedAt:     completedAt,
		GeneratedAt:     time.Now().Format(time.RFC1123),
		Roots:           rootPaths,
		ScannedFiles:    fileCount,
		MinimumScore:    minimumScore,
		MinimumSize:     formatReportBytes(minimumSize),
		ScoreBins:       make([]reportScoreBin, 12),
		MaximumScoreBin: 1,
	}
	uniqueFiles := make(map[string]struct{})
	candidateFiles := make(map[string]*reportCandidate)

	for score := 1; score <= 12; score++ {
		report.ScoreBins[score-1] = reportScoreBin{Score: score}
	}

	for _, finding := range findings {
		if !scoreMeetsMinimum(finding.Score, minimumScore) {
			continue
		}
		first, err := idx.GetScanFileByID(run.ID, finding.IDx)
		if err != nil {
			return reportData{}, err
		}
		second, err := idx.GetScanFileByID(run.ID, finding.IDy)
		if err != nil {
			return reportData{}, err
		}
		if !matchMeetsMinimumSize(first.Size, second.Size, minimumSize) {
			continue
		}

		smallerSize := first.Size
		if second.Size < smallerSize {
			smallerSize = second.Size
		}
		report.Findings = append(report.Findings, reportFinding{
			Score:              finding.Score,
			NameMatchScore:     finding.NameMatchScore,
			SizeMatchScore:     finding.SizeMatchScore,
			DurationMatchScore: finding.DurationMatchScore,
			HashMatchScore:     finding.HashMatchScore,
			First:              newReportFile(first.Path, first.Size),
			Second:             newReportFile(second.Path, second.Size),
			PotentialReclaim:   smallerSize,
			PotentialFormatted: formatReportBytes(smallerSize),
		})
		report.FindingCount++
		report.PotentialReclaimBytes += smallerSize
		if finding.Score >= 1 && finding.Score <= len(report.ScoreBins) {
			report.ScoreBins[finding.Score-1].Count++
		}
		uniqueFiles[first.Path] = struct{}{}
		uniqueFiles[second.Path] = struct{}{}
		addReportCandidate(candidateFiles, first, finding.Score)
		addReportCandidate(candidateFiles, second, finding.Score)
	}

	report.AffectedFileCount = len(uniqueFiles)
	report.PotentialReclaimFormatted = formatReportBytes(report.PotentialReclaimBytes)
	report.CandidateFiles = make([]reportCandidate, 0, len(candidateFiles))
	for _, candidate := range candidateFiles {
		report.CandidateFiles = append(report.CandidateFiles, *candidate)
	}
	sort.Slice(report.CandidateFiles, func(left, right int) bool {
		if report.CandidateFiles[left].Size != report.CandidateFiles[right].Size {
			return report.CandidateFiles[left].Size > report.CandidateFiles[right].Size
		}
		return report.CandidateFiles[left].Path < report.CandidateFiles[right].Path
	})
	report.Groups = buildReportGroups(report.CandidateFiles, report.Findings)
	groupNumberByPath := make(map[string]int, len(report.CandidateFiles))
	for _, group := range report.Groups {
		for _, file := range group.Files {
			groupNumberByPath[file.Path] = group.Number
		}
	}
	for fileIndex := range report.CandidateFiles {
		report.CandidateFiles[fileIndex].GroupNumber = groupNumberByPath[report.CandidateFiles[fileIndex].Path]
	}
	for _, bin := range report.ScoreBins {
		if bin.Count > report.MaximumScoreBin {
			report.MaximumScoreBin = bin.Count
		}
	}
	return report, nil
}

func buildReportGroups(files []reportCandidate, findings []reportFinding) []reportSimilarityGroup {
	if len(files) == 0 {
		return nil
	}

	parents := make(map[string]string, len(files))
	ranks := make(map[string]int, len(files))
	for _, file := range files {
		parents[file.Path] = file.Path
	}
	var findRoot func(string) string
	findRoot = func(path string) string {
		parent := parents[path]
		if parent != path {
			parents[path] = findRoot(parent)
		}
		return parents[path]
	}
	for _, finding := range findings {
		firstRoot := findRoot(finding.First.Path)
		secondRoot := findRoot(finding.Second.Path)
		if firstRoot == secondRoot {
			continue
		}
		if ranks[firstRoot] < ranks[secondRoot] {
			parents[firstRoot] = secondRoot
			continue
		}
		parents[secondRoot] = firstRoot
		if ranks[firstRoot] == ranks[secondRoot] {
			ranks[firstRoot]++
		}
	}

	groups := make([]reportSimilarityGroup, 0)
	groupIndexByRoot := make(map[string]int)
	for _, file := range files {
		root := findRoot(file.Path)
		groupIndex, exists := groupIndexByRoot[root]
		if !exists {
			groupIndex = len(groups)
			groupIndexByRoot[root] = groupIndex
			groups = append(groups, reportSimilarityGroup{Number: groupIndex + 1})
		}
		group := &groups[groupIndex]
		file.GroupNumber = group.Number
		group.Files = append(group.Files, file)
	}
	for _, finding := range findings {
		root := findRoot(finding.First.Path)
		groups[groupIndexByRoot[root]].Matches = append(groups[groupIndexByRoot[root]].Matches, finding)
	}
	for groupIndex := range groups {
		group := &groups[groupIndex]
		if len(group.Files) == 0 {
			continue
		}
		group.LargestFile = group.Files[0]
		for _, file := range group.Files[1:] {
			group.SpaceBeyondLargestBytes += file.Size
		}
		group.SpaceBeyondLargestFormatted = formatReportBytes(group.SpaceBeyondLargestBytes)
	}
	return groups
}

func addReportCandidate(candidates map[string]*reportCandidate, file index.ScanFile, score int) {
	candidate, exists := candidates[file.Path]
	if !exists {
		candidate = &reportCandidate{
			Path:          file.Path,
			Size:          file.Size,
			Formatted:     formatReportBytes(file.Size),
			BestScore:     score,
			RemoveCommand: "rm -i -- " + shellQuote(file.Path),
		}
		candidates[file.Path] = candidate
	}
	candidate.FindingCount++
	if score > candidate.BestScore {
		candidate.BestScore = score
	}
}

func newReportFile(path string, size int64) reportFile {
	return reportFile{
		Path:          path,
		Size:          size,
		Formatted:     formatReportBytes(size),
		RemoveCommand: "rm -i -- " + shellQuote(path),
	}
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func formatReportBytes(size int64) string {
	units := []string{"B", "kB", "MB", "GB", "TB", "PB"}
	value := float64(size)
	unit := 0
	for value >= 1000 && unit < len(units)-1 {
		value /= 1000
		unit++
	}
	if unit == 0 {
		return fmt.Sprintf("%d %s", size, units[unit])
	}
	return fmt.Sprintf("%.2f %s", value, units[unit])
}

func samePathOrFile(first, second string) bool {
	firstAbs, firstErr := filepath.Abs(first)
	secondAbs, secondErr := filepath.Abs(second)
	if firstErr == nil && secondErr == nil && filepath.Clean(firstAbs) == filepath.Clean(secondAbs) {
		return true
	}
	firstInfo, firstErr := os.Stat(first)
	secondInfo, secondErr := os.Stat(second)
	return firstErr == nil && secondErr == nil && os.SameFile(firstInfo, secondInfo)
}

func writeHTMLReport(path string, report reportData) error {
	var output bytes.Buffer
	if err := htmlReportTemplate.Execute(&output, report); err != nil {
		return err
	}
	return os.WriteFile(path, output.Bytes(), 0o644)
}

var htmlReportTemplate = template.Must(template.New("report").Parse(`<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>MessMaid report — scan {{.ScanID}}</title>
  <style>
    :root { color-scheme: light; --ink: #17231f; --muted: #64736d; --line: #dce5df; --paper: #f4f7f4; --card: #fff; --accent: #28775b; --accent-light: #d9eee3; --warn: #7a5414; }
    * { box-sizing: border-box; }
    body { margin: 0; background: var(--paper); color: var(--ink); font: 15px/1.5 system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; }
    main { max-width: 1440px; margin: 0 auto; padding: 32px 22px 56px; }
    header { margin-bottom: 24px; }
    h1 { margin: 0 0 6px; font-size: clamp(1.7rem, 3vw, 2.5rem); letter-spacing: -.035em; }
    h2 { margin: 0 0 14px; font-size: 1.15rem; }
    p { margin: 8px 0; }
    .muted, .meta { color: var(--muted); }
    .meta { font-size: .9rem; }
    .stats { display: grid; grid-template-columns: repeat(auto-fit, minmax(190px, 1fr)); gap: 12px; margin: 20px 0; }
    .card, .stat { border: 1px solid var(--line); background: var(--card); border-radius: 12px; box-shadow: 0 2px 8px #18352b08; }
    .stat { padding: 16px 18px; }
    .stat span { display: block; color: var(--muted); font-size: .85rem; }
    .stat strong { display: block; margin-top: 5px; font-size: 1.45rem; }
    .card { padding: 18px; margin: 16px 0; }
    .score-chart { display: grid; grid-template-columns: 90px minmax(120px, 1fr) 45px; gap: 5px 12px; align-items: center; max-width: 650px; }
    .score-chart label, .score-chart b { font-size: .86rem; }
    progress { width: 100%; height: 12px; accent-color: var(--accent); }
    .note { border-left: 4px solid #d6a64a; background: #fff8e9; color: #473713; padding: 12px 14px; border-radius: 4px 8px 8px 4px; }
    .toolbar { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 12px; }
    .toolbar input { width: min(100%, 380px); padding: 10px 12px; border: 1px solid var(--line); border-radius: 8px; font: inherit; }
    .filters { display: flex; flex-wrap: wrap; align-items: end; gap: 9px; }
    .filters label { color: var(--muted); font-size: .82rem; }
    .filters input, .filters select { display: block; min-width: 125px; margin-top: 3px; padding: 8px 9px; border: 1px solid var(--line); border-radius: 7px; background: #fff; color: var(--ink); font: inherit; }
    .filter-error { min-height: 1.4em; color: #a13e30; font-size: .85rem; }
    .table-wrap { overflow-x: auto; }
    table { width: 100%; border-collapse: collapse; min-width: 900px; }
    th, td { padding: 13px 12px; border-bottom: 1px solid var(--line); text-align: left; vertical-align: top; }
    th { color: var(--muted); font-size: .8rem; text-transform: uppercase; letter-spacing: .04em; }
    tr:last-child td { border-bottom: 0; }
    .score { display: inline-block; padding: 3px 9px; border-radius: 20px; color: #15583f; background: var(--accent-light); font-weight: 700; white-space: nowrap; }
    .path { display: block; overflow-wrap: anywhere; font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: .86rem; }
    .file-size { display: block; margin: 3px 0 8px; color: var(--muted); font-size: .85rem; }
    button { border: 1px solid #b7cfc2; border-radius: 7px; background: #eff8f2; color: #15583f; padding: 7px 9px; font: inherit; font-size: .82rem; font-weight: 650; cursor: pointer; }
    button:hover { background: #dff0e5; }
    button:focus-visible, input:focus-visible { outline: 3px solid #79b99a; outline-offset: 2px; }
    details { margin-top: 7px; color: var(--muted); font-size: .83rem; }
    details summary { cursor: pointer; }
    .similarity-group { margin: 10px 0; padding: 12px; border: 1px solid var(--line); border-radius: 9px; }
    .similarity-group > summary { color: var(--ink); font-weight: 700; }
    .group-meta { margin: 10px 0; color: var(--muted); font-size: .88rem; }
    .group-matches { margin: 12px 0 2px; }
    .group-matches li { margin: 7px 0; overflow-wrap: anywhere; }
    .group-matches code { overflow-wrap: anywhere; }
    .empty { color: var(--muted); text-align: center; padding: 26px; }
    footer { color: var(--muted); font-size: .85rem; margin-top: 20px; }
    @media (max-width: 600px) { main { padding: 22px 12px 36px; } .card { padding: 14px; } }
  </style>
</head>
<body>
<main>
  <header>
    <h1>MessMaid findings</h1>
    <p class="meta">Latest completed scan {{.ScanID}} · started {{.StartedAt}}{{if .CompletedAt}} · completed {{.CompletedAt}}{{end}} · report generated {{.GeneratedAt}}</p>
    {{if .Roots}}<p class="meta">Roots: {{range $i, $root := .Roots}}{{if $i}} · {{end}}{{$root}}{{end}}</p>{{end}}
  </header>

  <section class="stats" aria-label="Report summary">
    <div class="stat"><span>Findings shown</span><strong>{{.FindingCount}}</strong></div>
    <div class="stat"><span>Unique files in findings</span><strong>{{.AffectedFileCount}}</strong></div>
    <div class="stat"><span>Scanned files</span><strong>{{.ScannedFiles}}</strong></div>
    <div class="stat"><span>Potential space in smaller files*</span><strong>{{.PotentialReclaimFormatted}}</strong></div>
  </section>

  <section class="card" aria-labelledby="score-heading">
    <h2 id="score-heading">Similarity score distribution</h2>
    <div class="score-chart">
      {{range .ScoreBins}}
      <label>Score {{.Score}}</label><progress value="{{.Count}}" max="{{$.MaximumScoreBin}}">{{.Count}}</progress><b>{{.Count}}</b>
      {{end}}
    </div>
  </section>

  <section class="card" aria-labelledby="groups-heading">
    <h2 id="groups-heading">Connected match groups</h2>
    <p class="muted">Each group gathers files connected by one or more saved pair matches. Expand a group to review its files and exact matched pairs.</p>
    {{if .Groups}}
      {{range .Groups}}
      <details class="similarity-group" id="group-{{.Number}}">
        <summary>Group {{.Number}} · {{len .Files}} files · {{len .Matches}} matched pairs · largest {{.LargestFile.Formatted}}</summary>
        <p class="group-meta">{{.SpaceBeyondLargestFormatted}} in files beyond the largest file, if you decide to keep that one.</p>
        <div class="table-wrap">
          <table>
            <thead><tr><th>File</th><th>Size</th><th>Best score</th><th>Matches</th><th>Action</th></tr></thead>
            <tbody>
              {{range .Files}}
              <tr>
                <td><span class="path">{{.Path}}</span></td>
                <td>{{.Formatted}}</td>
                <td><span class="score">{{.BestScore}} / 12</span></td>
                <td>{{.FindingCount}}</td>
                <td><button type="button" class="copy-command" data-command="{{.RemoveCommand}}">Copy rm command</button></td>
              </tr>
              {{end}}
            </tbody>
          </table>
        </div>
        <details class="group-matches">
          <summary>Exact matched pairs ({{len .Matches}})</summary>
          <ol>
            {{range .Matches}}
            <li><span class="score">{{.Score}} / 12</span> <code>{{.First.Path}}</code> ↔ <code>{{.Second.Path}}</code><br><span class="muted">Name {{.NameMatchScore}} · size {{.SizeMatchScore}} · duration {{.DurationMatchScore}} · sample {{.HashMatchScore}}</span></li>
            {{end}}
          </ol>
        </details>
      </details>
      {{end}}
    {{else}}<p class="empty">No match groups in this report.</p>{{end}}
    <p class="note"><strong>Check the pair list before choosing one file to keep.</strong> Group membership is transitive: two files in a group may be connected through another file without having a direct match with each other.</p>
  </section>

  <section class="card" aria-labelledby="candidate-files-heading">
    <div class="toolbar">
      <div>
        <h2 id="candidate-files-heading">Files to review</h2>
        <span class="muted" id="candidate-count" aria-live="polite">Showing {{len .CandidateFiles}} of {{.AffectedFileCount}} candidate files</span>
      </div>
      <div class="filters">
        <label>Minimum size<input id="candidate-min-size" type="text" inputmode="decimal" placeholder="e.g. 1GB" autocomplete="off"></label>
        <label>Maximum size<input id="candidate-max-size" type="text" inputmode="decimal" placeholder="e.g. 2GB" autocomplete="off"></label>
        <button type="button" id="clear-size-limits">All sizes</button>
        <label>Sort by<select id="candidate-sort"><option value="largest">Largest first</option><option value="smallest">Smallest first</option><option value="score">Highest score</option></select></label>
        <label>Path<input id="candidate-search" type="search" placeholder="Filter paths" autocomplete="off"></label>
      </div>
    </div>
    <p class="filter-error" id="candidate-filter-error" role="status"></p>
    {{if .CandidateFiles}}
    <div class="table-wrap">
      <table class="candidate-table">
        <thead><tr><th>File</th><th>Size</th><th>Group</th><th>Best score</th><th>Matches</th><th>Action</th></tr></thead>
        <tbody id="candidate-files">
          {{range .CandidateFiles}}
          <tr class="candidate-row" data-size="{{.Size}}" data-score="{{.BestScore}}">
            <td><span class="path">{{.Path}}</span></td>
            <td>{{.Formatted}}</td>
            <td><a class="group-link" href="#group-{{.GroupNumber}}">Group {{.GroupNumber}}</a></td>
            <td><span class="score">{{.BestScore}} / 12</span></td>
            <td>{{.FindingCount}}</td>
            <td><button type="button" class="copy-command" data-command="{{.RemoveCommand}}">Copy rm command</button></td>
          </tr>
          {{end}}
        </tbody>
      </table>
    </div>
    {{else}}<p class="empty">No candidate files in this report.</p>{{end}}
    <p class="muted">Size limits are inclusive. Blank limits show all sizes. Size units match the CLI, including GB and GiB.</p>
  </section>

  <section class="card" aria-labelledby="findings-heading">
    <div class="toolbar">
      <div><h2 id="findings-heading">Findings</h2><span class="muted">Minimum score {{.MinimumScore}} · minimum size {{.MinimumSize}} per file</span></div>
      <label><span class="muted">Filter paths</span><br><input id="findings-filter" type="search" placeholder="Search this report" autocomplete="off"></label>
    </div>
    {{if .Findings}}
    <div class="table-wrap">
      <table>
        <thead><tr><th>Match</th><th>First file</th><th>Second file</th><th>Smaller side</th></tr></thead>
        <tbody id="findings-body">
          {{range .Findings}}
          <tr class="finding-row">
            <td><span class="score">{{.Score}} / 12</span><details><summary>Score details</summary><div>Name {{.NameMatchScore}} · size {{.SizeMatchScore}} · duration {{.DurationMatchScore}} · sample {{.HashMatchScore}}</div></details></td>
            <td><span class="path">{{.First.Path}}</span><span class="file-size">{{.First.Formatted}}</span><button type="button" class="copy-command" data-command="{{.First.RemoveCommand}}">Copy rm command</button></td>
            <td><span class="path">{{.Second.Path}}</span><span class="file-size">{{.Second.Formatted}}</span><button type="button" class="copy-command" data-command="{{.Second.RemoveCommand}}">Copy rm command</button></td>
            <td>{{.PotentialFormatted}}</td>
          </tr>
          {{end}}
        </tbody>
      </table>
    </div>
    {{else}}<p class="empty">No findings match these filters.</p>{{end}}
  </section>

  <p class="note"><strong>Review before deleting.</strong> Similarity scores are heuristic, not proof that files are duplicates. Each copied POSIX shell command uses <code>rm -i</code> to ask before removing that one file. The potential space total adds the smaller file from every finding, so overlapping matches can make it an overestimate.</p>
  <footer>Commands are copied only when you click a button. This report does not delete files.</footer>
</main>
<script>
  document.querySelectorAll('.copy-command').forEach(button => {
    button.addEventListener('click', async () => {
      const command = button.dataset.command || '';
      let copied = false;
      try {
        if (navigator.clipboard && window.isSecureContext) {
          await navigator.clipboard.writeText(command);
          copied = true;
        } else {
          const field = document.createElement('textarea');
          field.value = command;
          field.setAttribute('readonly', '');
          field.style.position = 'fixed';
          field.style.left = '-9999px';
          document.body.appendChild(field);
          field.select();
          copied = document.execCommand('copy');
          field.remove();
        }
      } catch (_) {
        copied = false;
      }
      const original = 'Copy rm command';
      button.textContent = copied ? 'Copied' : 'Copy failed';
      window.setTimeout(() => { button.textContent = original; }, 1600);
    });
  });

  const filter = document.getElementById('findings-filter');
  if (filter) {
    filter.addEventListener('input', () => {
      const query = filter.value.trim().toLocaleLowerCase();
      document.querySelectorAll('.finding-row').forEach(row => {
        row.hidden = !row.textContent.toLocaleLowerCase().includes(query);
      });
    });
  }

  const candidateBody = document.getElementById('candidate-files');
  if (candidateBody) {
    const minInput = document.getElementById('candidate-min-size');
    const maxInput = document.getElementById('candidate-max-size');
    const pathInput = document.getElementById('candidate-search');
    const sortInput = document.getElementById('candidate-sort');
    const countLabel = document.getElementById('candidate-count');
    const errorLabel = document.getElementById('candidate-filter-error');
    const rows = Array.from(candidateBody.querySelectorAll('.candidate-row'));
    const parseSize = input => {
      const value = input.trim();
      if (!value) return null;
      const match = value.match(/^((?:\d+(?:\.\d*)?|\.\d+))\s*(B|KB|MB|GB|TB|KIB|MIB|GIB|TIB)?$/i);
      if (!match) return NaN;
      const units = { B: 1, KB: 1000, MB: 1000000, GB: 1000000000, TB: 1000000000000, KIB: 1024, MIB: 1048576, GIB: 1073741824, TIB: 1099511627776 };
      const amount = Number(match[1]);
      const multiplier = units[(match[2] || 'B').toUpperCase()];
      const result = Math.ceil(amount * multiplier);
      return Number.isFinite(result) ? result : NaN;
    };
    const markInvalid = (input, invalid) => {
      if (invalid) input.setAttribute('aria-invalid', 'true');
      else input.removeAttribute('aria-invalid');
    };
    const applyCandidateFilters = () => {
      const min = parseSize(minInput.value);
      const max = parseSize(maxInput.value);
      const badMin = Number.isNaN(min);
      const badMax = Number.isNaN(max);
      markInvalid(minInput, badMin);
      markInvalid(maxInput, badMax);
      if (badMin || badMax || (min !== null && max !== null && min > max)) {
        errorLabel.textContent = badMin || badMax ? 'Enter a size such as 1GB or 500MiB.' : 'Minimum size must not exceed maximum size.';
        countLabel.textContent = 'Fix the size limits to filter files';
        return;
      }
      errorLabel.textContent = '';
      const query = pathInput.value.trim().toLocaleLowerCase();
      const mode = sortInput.value;
      const ordered = rows.slice().sort((first, second) => {
        const firstSize = Number(first.dataset.size);
        const secondSize = Number(second.dataset.size);
        let difference = mode === 'smallest' ? firstSize - secondSize : secondSize - firstSize;
        if (mode === 'score') {
          difference = Number(second.dataset.score) - Number(first.dataset.score) || secondSize - firstSize;
        }
        if (difference !== 0) return difference;
        return first.querySelector('.path').textContent.localeCompare(second.querySelector('.path').textContent);
      });
      let shown = 0;
      ordered.forEach(row => {
        const size = Number(row.dataset.size);
        const pathMatches = row.textContent.toLocaleLowerCase().includes(query);
        const sizeMatches = (min === null || size >= min) && (max === null || size <= max);
        row.hidden = !(pathMatches && sizeMatches);
        if (!row.hidden) shown++;
        candidateBody.appendChild(row);
      });
      countLabel.textContent = 'Showing ' + shown + ' of ' + rows.length + ' candidate files';
    };
    [minInput, maxInput, pathInput, sortInput].forEach(input => {
      input.addEventListener('input', applyCandidateFilters);
      input.addEventListener('change', applyCandidateFilters);
    });
    document.getElementById('clear-size-limits').addEventListener('click', () => {
      minInput.value = '';
      maxInput.value = '';
      applyCandidateFilters();
    });
    applyCandidateFilters();
  }
  document.querySelectorAll('.group-link').forEach(link => {
    link.addEventListener('click', () => {
      const group = document.querySelector(link.getAttribute('href'));
      if (group) group.open = true;
    });
  });
</script>
</body>
</html>
`))
