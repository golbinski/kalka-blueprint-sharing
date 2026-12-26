package cli

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	bp "github.com/golbinski/kalka/internal/blueprint"
	"github.com/golbinski/kalka/internal/docfolder"
)

// baseTree writes the Markdown files that the paths, files or folders in
// repositories, held at a commit into a new temporary folder, which the
// caller removes. at is the file that each of them, by its absolute path, is
// written to. It reads git objects only: the working tree and the
// index stay as they are (spec 12.4).
func baseTree(commit string, paths []string) (dir string, at map[string]string, err error) {
	at = map[string]string{}
	dir, err = os.MkdirTemp("", "kalka-base-")
	if err != nil {
		return "", nil, err
	}
	defer func() {
		if err != nil {
			os.RemoveAll(dir)
		}
	}()
	written := 0
	for i, p := range paths {
		in, base := p, ""
		if st, err := os.Stat(p); err != nil || !st.IsDir() {
			in, base = filepath.Dir(p), filepath.Base(p)
		}
		// git resolves links on the way; the prefix is what it calls in.
		prefix, err := git(in, nil, "rev-parse", "--show-prefix")
		if err != nil {
			return dir, nil, err
		}
		hash, err := git(in, nil, "rev-parse", "--verify", "--quiet", "--end-of-options", commit+"^{commit}")
		if err != nil {
			return dir, nil, fmt.Errorf("%s names no commit of the repository of %s", commit, p)
		}
		tree := []string{"ls-tree", "-r", "-z", "--full-tree", strings.TrimSpace(string(hash))}
		under := strings.TrimSuffix(strings.TrimSuffix(string(prefix), "\n"), "/")
		if base != "" {
			under = strings.TrimPrefix(under+"/"+base, "/")
		}
		if under != "" {
			tree = append(tree, "--", ":(literal)"+under)
		}
		list, err := git(in, nil, tree...)
		if err != nil {
			return dir, nil, err
		}
		var ask bytes.Buffer
		var names []string
		for _, l := range strings.Split(string(list), "\x00") {
			meta, name, ok := strings.Cut(l, "\t")
			f := strings.Fields(meta)
			if !ok || len(f) != 3 || f[1] != "blob" || f[0] == "120000" || !strings.EqualFold(filepath.Ext(name), ".md") || hidden(strings.TrimPrefix(name, under)) {
				continue
			}
			ask.WriteString(f[2] + "\n")
			names = append(names, name)
		}
		if len(names) == 0 {
			continue
		}
		blobs, err := git(in, &ask, "cat-file", "--batch")
		if err != nil {
			return dir, nil, err
		}
		for _, name := range names {
			head, rest, ok := bytes.Cut(blobs, []byte("\n"))
			f := strings.Fields(string(head))
			if !ok || len(f) != 3 {
				return dir, nil, fmt.Errorf("git answered %q", head)
			}
			size, err := strconv.Atoi(f[2])
			if err != nil || size < 0 || len(rest) < size+1 {
				return dir, nil, fmt.Errorf("git answered %q", head)
			}
			// The names do not matter: a domain is known by its frontmatter.
			file := filepath.Join(dir, fmt.Sprintf("%d-%d.md", i, written))
			if err := os.WriteFile(file, rest[:size], 0o600); err != nil {
				return dir, nil, err
			}
			if abs, err := filepath.Abs(filepath.Join(p, filepath.FromSlash(strings.TrimPrefix(name, under)))); err == nil {
				at[abs] = file
			}
			written++
			blobs = rest[size+1:]
		}
	}
	return dir, at, nil
}

// wasAt is the document at path as it was in the base: the one with its
// kalka_id, wherever it was, or the one that had its path. Nil when there was
// none.
func wasAt(path string, at map[string]string, before *docfolder.Folder) *bp.Document {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	now, err := bp.Parse(raw)
	if err != nil || len(now.Walkthroughs()) == 0 {
		return nil
	}
	if id := now.KalkaID(); id != "" {
		if d := before.ByID(id); d != nil {
			return d
		}
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil
	}
	raw, err = os.ReadFile(at[abs])
	if err != nil {
		return nil
	}
	was, err := bp.Parse(raw)
	if err != nil || was.KalkaID() != "" && !strings.EqualFold(was.KalkaID(), now.KalkaID()) {
		return nil // another document had this path
	}
	return was
}

// hidden reports a path through a dot-directory, which kalka leaves out.
func hidden(path string) bool {
	for _, s := range strings.Split(filepath.ToSlash(filepath.Dir(path)), "/") {
		if len(s) > 1 && s[0] == '.' {
			return true
		}
	}
	return false
}

// git runs one git command in dir and returns its output.
func git(dir string, in *bytes.Buffer, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if in != nil {
		cmd.Stdin = in
	}
	var out, msg bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &msg
	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, errors.New("git is not installed")
		}
		if m := strings.TrimSpace(msg.String()); m != "" {
			return nil, errors.New(m)
		}
		return nil, fmt.Errorf("git %s: %w", args[0], err)
	}
	return out.Bytes(), nil
}
