package test

import (
	"bytes"
	"encoding/json"
	"eptablegenerator/msw/config"
	"eptablegenerator/msw/gen"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"testing"
)

func TestGeneratorMSW(t *testing.T) {
	t.Log("TestGeneratorMSW")

	p, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	c := &config.Config{
		MswConfig: path.Join(p, "WorldConfig.config"),
		SourceDir: p,
		DestDir:   p,
		CsvDir:    p,
	}

	if err := gen.Generate(c); err != nil {
		t.Fatal(err)
	}
}

// TestGeneratorMSWStripsMakerBOM 은 메이커가 다시 저장한 파일을 원래 형태로 되돌리는지,
// 그리고 이미 같은 내용이면 다시 쓰지 않는지 확인합니다.
//
// MSW 메이커는 데이터셋을 열거나 새로고침할 때 .csv 를 UTF-8 BOM + CRLF 로 다시 저장합니다.
// 표의 내용은 그대로이므로, 생성기를 다시 돌리면 BOM 이 없는 원래 형태로 돌아와야 합니다.
func TestGeneratorMSWStripsMakerBOM(t *testing.T) {
	p, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	out := t.TempDir()

	c := &config.Config{
		MswConfig: path.Join(p, "WorldConfig.config"),
		SourceDir: p,
		DestDir:   out,
		CsvDir:    out,
	}

	if err := gen.Generate(c); err != nil {
		t.Fatal(err)
	}

	csvFiles, err := filepath.Glob(filepath.Join(out, "*.csv"))
	if err != nil {
		t.Fatal(err)
	}

	if len(csvFiles) == 0 {
		t.Fatal("no csv files were generated")
	}

	// 생성 직후의 내용을 기억해 둡니다.
	want := map[string][]byte{}
	for _, file := range csvFiles {
		content, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}

		want[file] = content

		if bytes.HasPrefix(content, []byte{0xEF, 0xBB, 0xBF}) {
			t.Fatalf("%s was generated with a BOM", filepath.Base(file))
		}
	}

	// 메이커가 다시 저장한 상태를 흉내냅니다 (BOM + CRLF).
	for _, file := range csvFiles {
		rewritten := append([]byte{0xEF, 0xBB, 0xBF}, bytes.ReplaceAll(want[file], []byte("\n"), []byte("\r\n"))...)
		if err := os.WriteFile(file, rewritten, 0644); err != nil {
			t.Fatal(err)
		}
	}

	// 다시 생성하면 BOM 과 개행이 원래대로 돌아와야 합니다.
	if err := gen.Generate(c); err != nil {
		t.Fatal(err)
	}

	for file, expected := range want {
		got, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}

		if !bytes.Equal(got, expected) {
			t.Errorf("%s was not restored to the generated form", filepath.Base(file))
		}
	}

	// 이미 같은 내용이면 파일을 건드리지 않아야 합니다.
	stats := map[string]os.FileInfo{}
	for _, file := range csvFiles {
		info, err := os.Stat(file)
		if err != nil {
			t.Fatal(err)
		}

		stats[file] = info
	}

	if err := gen.Generate(c); err != nil {
		t.Fatal(err)
	}

	for file, before := range stats {
		after, err := os.Stat(file)
		if err != nil {
			t.Fatal(err)
		}

		if !after.ModTime().Equal(before.ModTime()) {
			t.Errorf("%s was rewritten even though its contents did not change", filepath.Base(file))
		}
	}
}

// TestGeneratorMSWRefreshesGitIndex 는 내용은 그대로인데 git 에서 수정됨으로 잡히는 생성 파일을
// 생성기가 정리하는지, 그리고 내용이 실제로 바뀐 파일은 스테이징하지 않는지 확인합니다.
//
// 메이커가 CRLF 로 다시 저장한 파일이 그 상태로 add 되면 인덱스에는 CRLF 크기가 남습니다.
// 생성기가 LF 로 되돌리면 git 이 저장하는 내용은 같아도 크기가 달라서, git 은 내용을 보지 않고
// 수정됨으로 판단합니다 (git status 에는 수정됨, git diff 에는 0 줄).
func TestGeneratorMSWRefreshesGitIndex(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not found")
	}

	p, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	repo := t.TempDir()

	git := func(args ...string) string {
		t.Helper()

		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}

		return string(out)
	}

	git("init", "-q")
	git("config", "user.name", "test")
	git("config", "user.email", "test@example.com")
	git("config", "core.autocrlf", "false")

	if err := os.WriteFile(filepath.Join(repo, ".gitattributes"), []byte("*.csv text eol=lf\n*.mlua text eol=lf\n"), 0644); err != nil {
		t.Fatal(err)
	}

	// 실제 프로젝트처럼 저장소 최상위가 아닌 하위 폴더에 생성합니다.
	scriptDir := filepath.Join(repo, "Scripts", "Table")
	csvDir := filepath.Join(repo, "Table")
	for _, dir := range []string{scriptDir, csvDir} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}

	refreshOff := false
	c := &config.Config{
		MswConfig:  path.Join(p, "WorldConfig.config"),
		SourceDir:  p,
		DestDir:    scriptDir,
		CsvDir:     csvDir,
		GitRefresh: &refreshOff,
	}

	if err := gen.Generate(c); err != nil {
		t.Fatal(err)
	}

	git("add", "-A")
	git("commit", "-q", "-m", "generated")

	generated, err := filepath.Glob(filepath.Join(csvDir, "*.csv"))
	if err != nil {
		t.Fatal(err)
	}

	mlua, err := filepath.Glob(filepath.Join(scriptDir, "*.mlua"))
	if err != nil {
		t.Fatal(err)
	}

	generated = append(generated, mlua...)
	if len(generated) == 0 {
		t.Fatal("no files were generated")
	}

	// 메이커가 CRLF 로 다시 저장한 파일이 그대로 add 된 상황을 만듭니다.
	for _, file := range generated {
		content, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(file, bytes.ReplaceAll(content, []byte("\n"), []byte("\r\n")), 0644); err != nil {
			t.Fatal(err)
		}
	}

	git("add", "-A")
	if status := git("status", "--porcelain"); status != "" {
		t.Fatalf("CRLF re-save should not change git content, got:\n%s", status)
	}

	// git 인덱스 정리 없이 생성기가 LF 로 되돌리면 내용은 같아도 수정됨으로 잡힙니다 (재현 확인).
	if err := gen.Generate(c); err != nil {
		t.Fatal(err)
	}

	if status := git("status", "--porcelain"); status == "" {
		t.Fatal("expected phantom modifications before the index refresh; the test no longer reproduces the issue")
	}

	if diff := git("diff", "--stat"); diff != "" {
		t.Fatalf("phantom modifications should have no content diff, got:\n%s", diff)
	}

	// 정리를 켜고 다시 돌리면 수정됨이 사라지고, 스테이징된 것도 없어야 합니다.
	c.GitRefresh = nil

	if err := gen.Generate(c); err != nil {
		t.Fatal(err)
	}

	if status := git("status", "--porcelain"); status != "" {
		t.Fatalf("generated files should be clean after the index refresh, got:\n%s", status)
	}

	// 내용이 실제로 다른 파일은 스테이징하지 않고 그대로 수정됨으로 남겨야 합니다.
	csvFile := generated[0]
	original, err := os.ReadFile(csvFile)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(csvFile, append(append([]byte{}, original...), []byte("edited,row\n")...), 0644); err != nil {
		t.Fatal(err)
	}

	git("commit", "-q", "-am", "edited")

	if err := gen.Generate(c); err != nil {
		t.Fatal(err)
	}

	if staged := git("diff", "--cached", "--name-only"); staged != "" {
		t.Fatalf("real changes must not be staged, got:\n%s", staged)
	}

	want := " M Table/" + filepath.Base(csvFile) + "\n"
	if status := git("status", "--porcelain"); status != want {
		t.Fatalf("expected only the really changed file to stay modified, got:\n%s", status)
	}
}

// TestGeneratorMSWUserDatasetMakerForm 은 새 .userdataset 을 메이커가 저장하는 형태
// (2칸 들여쓰기, CRLF, 마지막 줄바꿈 없음)로 만드는지 확인합니다.
// 형태가 다르면 메이커가 처음 저장할 때 내용이 그대로인데도 파일 전체가 바뀐 것으로 잡힙니다.
func TestGeneratorMSWUserDatasetMakerForm(t *testing.T) {
	p, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	out := t.TempDir()

	c := &config.Config{
		MswConfig: path.Join(p, "WorldConfig.config"),
		SourceDir: p,
		DestDir:   out,
		CsvDir:    out,
	}

	if err := gen.Generate(c); err != nil {
		t.Fatal(err)
	}

	files, err := filepath.Glob(filepath.Join(out, "*.userdataset"))
	if err != nil {
		t.Fatal(err)
	}

	if len(files) == 0 {
		t.Fatal("no userdataset files were generated")
	}

	mswData, err := os.ReadFile(c.MswConfig)
	if err != nil {
		t.Fatal(err)
	}

	var mswConfig config.MswConfig
	if err := json.Unmarshal(mswData, &mswConfig); err != nil {
		t.Fatal(err)
	}

	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}

		name := filepath.Base(file)

		if !bytes.HasPrefix(content, []byte("{\r\n  \"Id\": \"\",\r\n")) {
			t.Errorf("%s does not start in the Maker form (2-space indent, CRLF): %q", name, content[:min(len(content), 32)])
		}

		if bytes.Contains(bytes.ReplaceAll(content, []byte("\r\n"), nil), []byte("\n")) {
			t.Errorf("%s has a bare LF line ending", name)
		}

		if bytes.HasSuffix(content, []byte("\n")) {
			t.Errorf("%s ends with a newline; Maker writes none", name)
		}

		var ds struct {
			CoreVersion string `json:"CoreVersion"`
		}
		if err := json.Unmarshal(content, &ds); err != nil {
			t.Fatalf("%s is not valid JSON: %v", name, err)
		}

		if ds.CoreVersion != mswConfig.CoreVersion {
			t.Errorf("%s CoreVersion = %q, want %q", name, ds.CoreVersion, mswConfig.CoreVersion)
		}
	}
}
