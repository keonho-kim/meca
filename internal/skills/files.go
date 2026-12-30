// Purpose: Read regular skill files through a pinned directory and enforce access limits.
// Pattern: Filesystem I/O boundary.
// Usage: Discovery, loading and resource reads share openRoot and openRegular.
// Related: internal/skills/reader.go, internal/skills/resources.go.
package skills

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"unicode/utf8"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/filemeta"
	"github.com/keonho-kim/meca/internal/skills/instruction"
)

func (r *Reader) openRoot(ctx context.Context, path string) (*os.Root, string, error) {
	if r.check == nil || r.redact == nil {
		return nil, "", faults.Errorf(diagcatalog.SkillsSkillAccessBoundaryIsRequired)
	}
	actual, err := filepath.EvalSymlinks(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, "", ErrNotFound
	}
	if err != nil {
		return nil, "", err
	}
	if err := r.check(actual); err != nil {
		return nil, "", err
	}
	before, err := os.Stat(actual)
	if err != nil {
		return nil, "", err
	}
	var root *os.Root
	if confined, ok := ctx.Value(readRootKey{}).(*os.Root); ok && confined != nil {
		var relative string
		relative, err = filepath.Rel(confined.Name(), actual)
		if err != nil || !filepath.IsLocal(relative) {
			return nil, "", faults.Errorf(diagcatalog.SkillsSkillPathIsOutsideProjectScope, ErrInvalid)
		}
		root, err = confined.OpenRoot(relative)
	} else {
		root, err = os.OpenRoot(actual)
	}
	if err != nil {
		return nil, "", err
	}
	after, err := root.Stat(".")
	if err != nil || !os.SameFile(before, after) {
		return nil, "", errors.Join(faults.Errorf(diagcatalog.SkillsSkillDirectoryChangedDuringOpen), err, root.Close())
	}
	return root, actual, nil
}

func openRegular(root *os.Root, name string, limit int64) (*os.File, os.FileInfo, error) {
	file, err := root.OpenFile(name, os.O_RDONLY|filemeta.Nonblock, 0)
	if err != nil {
		return nil, nil, err
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() < 0 || info.Size() > limit {
		return nil, nil, errors.Join(faults.Errorf(diagcatalog.SkillsARegularFileWithinTheSizeLimit, ErrLimit), err, file.Close())
	}
	return file, info, nil
}

// Search borrows one buffer for a batch. Metadata reads need no body buffer.
type documentRead struct {
	metadataOnly bool
	search       *documentBuffer
}

type documentBuffer []byte

func (b *documentBuffer) read(file *os.File, size int64) ([]byte, error) {
	if b == nil {
		b = new(documentBuffer)
	}
	if int64(len(*b)) < size {
		*b = make([]byte, min(MaxDocumentBytes, max(2*len(*b), int(size))))
	}
	data := (*b)[:size]
	_, err := io.ReadFull(file, data)
	return data, err
}

func (r *Reader) document(ctx context.Context, path, scope string, read documentRead) (doc instruction.Document, actual string, err error) {
	if err = ctx.Err(); err != nil {
		return
	}
	root, actual, err := r.openRoot(ctx, path)
	if err != nil {
		return doc, actual, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	doc, err = r.documentAt(ctx, root, path, scope, actual, read)
	return doc, actual, err
}

// The invocation policy is read even on a cache hit. Only a verified, bounded
// document is shared, and the caller receives its own mutable metadata.
type recentSkill struct {
	path, actual, scope, revision string
	manual                        bool
	doc                           instruction.Document
}

func (r *Reader) documentAt(ctx context.Context, root *os.Root, path, scope, actual string, read documentRead) (doc instruction.Document, err error) {
	file, before, err := openRegular(root, "SKILL.md", MaxDocumentBytes)
	if err != nil {
		return doc, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	version := r.version()
	reuse := r.reuse && before.Size() <= MaxMetadataBytes
	var revision string
	if reuse {
		revision, err = resourceRevision(file, before, version)
		if err != nil {
			return doc, err
		}
		prev := r.lastSkill.Load()
		if prev != nil && prev.path == path && prev.actual == actual && prev.scope == scope && prev.revision == revision {
			md := prev.doc.Metadata
			md.ManualOnly = prev.manual
			if err := readInvocationPolicy(root, &md); err != nil {
				return doc, err
			}
			after, err := root.Stat("SKILL.md")
			if err != nil {
				return doc, err
			}
			current, err := resourceRevision(file, after, r.version())
			if err != nil {
				return doc, err
			}
			if current != prev.revision || !filemeta.SameSnapshot(before, after) {
				return doc, faults.Errorf(diagcatalog.SkillsSKILLMdChangedDuringRead, ErrInvalid)
			}
			if md.ManualOnly == prev.doc.ManualOnly {
				doc = prev.doc
				doc.Warnings = slices.Clone(doc.Warnings)
				if read.metadataOnly {
					doc.Body = ""
					doc.Revision = ""
				}
				return doc, ctx.Err()
			}
		}
	}
	var body []byte
	if read.metadataOnly {
		body, err = readMetadata(ctx, file)
	} else {
		body, err = read.search.read(file, before.Size())
	}
	if err != nil {
		return doc, err
	}
	after, err := root.Stat("SKILL.md")
	if err != nil {
		return doc, err
	}
	if !filemeta.SameSnapshot(before, after) || filemeta.ChangedAt(before) != filemeta.ChangedAt(after) {
		return doc, faults.Errorf(diagcatalog.SkillsSKILLMdChangedDuringRead, ErrInvalid)
	}
	meta, start, err := frontmatter(body[:min(len(body), MaxMetadataBytes)])
	if err != nil {
		return doc, err
	}
	doc.Metadata, err = parseMetadata(meta, filepath.Base(actual))
	if err != nil {
		return doc, err
	}
	doc.ID, doc.Source = scope+":"+filepath.Base(path), scope
	if scope == "path" {
		doc.ID = fmt.Sprintf("path:%x", sha256.Sum256([]byte(actual)))
	}
	doc.Description = r.clean(doc.Description)
	doc.Compatibility = r.clean(doc.Compatibility)
	if r.clean(doc.ID) != doc.ID || r.clean(doc.Name) != doc.Name {
		return doc, faults.Errorf(diagcatalog.SkillsProtectedCredentialInSkillIdentity, ErrInvalid)
	}
	manual := doc.ManualOnly
	if err = readInvocationPolicy(root, &doc.Metadata); err != nil {
		return doc, err
	}
	if read.metadataOnly {
		return doc, ctx.Err()
	}
	if !utf8.Valid(body) {
		return doc, faults.Errorf(diagcatalog.SkillsSKILLMdMustBeUTF, ErrInvalid)
	}
	raw := string(body[start:])
	doc.Body = r.clean(raw)
	if len(doc.Body) > MaxDocumentBytes {
		return doc, ErrLimit
	}
	// Search needs a revision only for a reusable document. Keep the
	// existing single-document fast path for repeated queries and loads.
	if read.search != nil && !reuse {
		return doc, ctx.Err()
	}
	metadata, err := json.Marshal(doc.Metadata)
	if err != nil {
		return doc, err
	}
	digest := sha256.New()
	_, _ = digest.Write(metadata)
	_, _ = digest.Write([]byte{0})
	if doc.Body == raw {
		_, _ = digest.Write(body[start:])
	} else {
		_, _ = io.WriteString(digest, doc.Body)
	}
	doc.Revision = fmt.Sprintf("%x", digest.Sum(nil))
	if reuse {
		current, err := resourceRevision(file, after, r.version())
		if err != nil || current != revision {
			return doc, errors.Join(err, faults.Errorf(diagcatalog.SkillsSKILLMdChangedDuringRead, ErrInvalid))
		}
		cached := doc
		cached.Warnings = slices.Clone(doc.Warnings)
		r.lastSkill.Store(&recentSkill{path, actual, scope, revision, manual, cached})
	}
	return doc, ctx.Err()
}

func readMetadata(ctx context.Context, file io.Reader) ([]byte, error) {
	reader := bufio.NewReaderSize(io.LimitReader(file, MaxMetadataBytes+1), 1024)
	var body []byte
	first := true
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		line, err := reader.ReadBytes('\n')
		if len(body)+len(line) > MaxMetadataBytes {
			return nil, ErrLimit
		}
		body = append(body, line...)
		marker := bytes.TrimSuffix(bytes.TrimSuffix(line, []byte("\n")), []byte("\r"))
		if first {
			if string(marker) != "---" {
				return nil, faults.Errorf(diagcatalog.SkillsSKILLMdRequiresYAMLFrontmatter, ErrInvalid)
			}
			first = false
		} else if string(marker) == "---" {
			return body, nil
		}
		if err != nil {
			return nil, faults.Errorf(diagcatalog.SkillsMissingFrontmatterTerminator, ErrInvalid)
		}
	}
}
