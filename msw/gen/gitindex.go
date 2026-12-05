package gen

import (
	"bytes"
	"errors"
	"log"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// refreshGitIndex 는 생성기가 맡은 파일 가운데, git 이 저장하는 내용(blob)은 인덱스와 같은데도
// 수정됨으로 잡히는 파일의 git 인덱스 정보(stat)만 다시 기록합니다.
//
// git 은 파일 크기가 인덱스에 기록된 크기와 다르면 내용을 비교하지 않고 바로 수정됨으로 봅니다.
// 메이커가 CRLF(+BOM)로 다시 저장한 파일이 그 상태로 add 되면 인덱스에는 CRLF 크기가 남는데,
// 생성기가 BOM 없는 LF 로 되돌리면 git 이 저장하는 내용은 같아도 크기가 달라져
// `git status` 에는 수정됨, `git diff` 에는 0 줄로 계속 남습니다.
// `git update-index --refresh` 는 크기가 다르면 내용을 보지 않으므로 이걸 풀지 못하고,
// 파일을 다시 add 해야 풀립니다.
//
// 내용이 인덱스와 같은 파일만 add 하므로 스테이징되는 변경은 없습니다. 내용이 실제로 바뀐 파일은
// 건드리지 않습니다. git 이 없거나 저장소 밖이거나 인덱스가 잠겨 있으면 로그만 남기고 넘어갑니다.
func refreshGitIndex(paths []string) {
	byDir := map[string][]string{}
	for _, p := range paths {
		abs, err := filepath.Abs(p)
		if err != nil {
			continue
		}

		dir := filepath.Dir(abs)
		byDir[dir] = append(byDir[dir], filepath.Base(abs))
	}

	dirs := make([]string, 0, len(byDir))
	for dir := range byDir {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)

	for _, dir := range dirs {
		n, err := refreshGitIndexInDir(dir, byDir[dir])
		if err != nil {
			log.Printf("Git index refresh skipped in '%s': %v\n", dir, err)
			continue
		}

		if n > 0 {
			log.Printf("Git index refreshed (content unchanged): %d file(s) in %s\n", n, dir)
		}
	}
}

// refreshGitIndexInDir 는 dir 안의 names 가운데 내용이 인덱스와 같은데 수정됨으로 잡히는 파일을
// 다시 add 하고, 그렇게 한 파일 수를 돌려줍니다. 경로는 dir 기준 상대 경로로 다룹니다
// (hash-object --stdin-paths 만 저장소 최상위 기준이라 prefix 를 붙입니다).
func refreshGitIndexInDir(dir string, names []string) (int, error) {
	out, err := runGit(dir, nil, "rev-parse", "--show-prefix")
	if err != nil {
		return 0, errors.New("not inside a git work tree")
	}

	prefix := strings.TrimSpace(string(out))

	wanted := map[string]bool{}
	for _, name := range names {
		wanted[name] = true
	}

	// 인덱스의 stat 정보와 다른 파일 목록. diff-files 는 인덱스를 갱신하지 않으므로
	// 크기·시각만 달라진 파일도 여기에 나옵니다. 하위 폴더 파일은 생성기 몫이 아니므로 뺍니다.
	out, err = runGit(dir, nil, "diff-files", "--relative", "--name-only", "-z", "--", ".")
	if err != nil {
		return 0, err
	}

	candidates := []string{}
	for _, name := range splitNull(out) {
		if wanted[name] {
			candidates = append(candidates, name)
		}
	}

	if len(candidates) == 0 {
		return 0, nil
	}

	// 인덱스에 기록된 blob. 충돌 중(stage 1~3)인 파일은 건드리지 않습니다.
	out, err = runGit(dir, nil, append([]string{"ls-files", "-s", "-z", "--"}, candidates...)...)
	if err != nil {
		return 0, err
	}

	indexBlob := map[string]string{}
	conflicted := map[string]bool{}
	for _, entry := range splitNull(out) {
		// "<mode> <blob> <stage>\t<path>"
		meta, name, ok := strings.Cut(entry, "\t")
		if !ok {
			continue
		}

		fields := strings.Fields(meta)
		if len(fields) != 3 {
			continue
		}

		if fields[2] != "0" {
			conflicted[name] = true
			continue
		}

		indexBlob[name] = fields[1]
	}

	tracked := []string{}
	for _, name := range candidates {
		if _, ok := indexBlob[name]; ok && !conflicted[name] {
			tracked = append(tracked, name)
		}
	}

	if len(tracked) == 0 {
		return 0, nil
	}

	// 작업 트리 파일을 git 이 저장할 형태(줄바꿈 변환 등 적용)로 해시합니다.
	// --stdin-paths 는 -C 로 옮긴 폴더가 아니라 저장소 최상위 기준으로 경로를 읽습니다.
	var stdin strings.Builder
	for _, name := range tracked {
		stdin.WriteString(prefix + name + "\n")
	}

	out, err = runGit(dir, []byte(stdin.String()), "hash-object", "--stdin-paths")
	if err != nil {
		return 0, err
	}

	hashes := strings.Fields(string(out))
	if len(hashes) != len(tracked) {
		return 0, errors.New("unexpected hash-object output")
	}

	same := []string{}
	for i, name := range tracked {
		if hashes[i] == indexBlob[name] {
			same = append(same, name)
		}
	}

	if len(same) == 0 {
		return 0, nil
	}

	if _, err := runGit(dir, nil, append([]string{"add", "--"}, same...)...); err != nil {
		return 0, err
	}

	return len(same), nil
}

func runGit(dir string, stdin []byte, args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	out, err := cmd.Output()
	if err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return nil, errors.New(msg)
		}

		return nil, err
	}

	return out, nil
}

func splitNull(b []byte) []string {
	parts := []string{}
	for _, p := range bytes.Split(b, []byte{0}) {
		if len(p) > 0 {
			parts = append(parts, string(p))
		}
	}

	return parts
}
