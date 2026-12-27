package workflow

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/gate"
)

const maxSessionBytes = 2 << 20
const maxTrustedBytes = 1 << 20

type envelope struct {
	Session   Session `json:"session"`
	Integrity string  `json:"integrity_sha256"`
}
type approvalEntry struct {
	Project string `json:"project"`
	Base    string `json:"base_commit"`
	Policy  string `json:"policy"`
	Digest  string `json:"policy_sha256"`
}

type verified struct {
	root        string
	sessionPath string
	parentInfo  os.FileInfo
	pins        Pins
}

// Start creates a new owner-selected local session outside the candidate
// checkout(s). It never overwrites an existing path. The unkeyed integrity
// digest detects accidental changes, not deliberate same-account forgery.
func Start(root, sessionPath string, pins Pins, maxCorrections int) (Session, error) {
	v, e := verifyInputs(root, sessionPath, pins)
	if e != nil {
		return Session{}, e
	}
	lock, e := acquire(v)
	if e != nil {
		return Session{}, e
	}
	defer lock.release()
	if _, e = os.Lstat(v.sessionPath); !os.IsNotExist(e) {
		return Session{}, errors.New("fichier de session existant ou inaccessible ; aucun écrasement")
	}
	id := make([]byte, 16)
	if _, e = rand.Read(id); e != nil {
		return Session{}, e
	}
	s, e := newSession(v.root, hex.EncodeToString(id), v.pins, maxCorrections)
	if e != nil {
		return Session{}, e
	}
	if e = writeNew(v, s); e != nil {
		return Session{}, e
	}
	return s, nil
}

// Load verifies the exact owner-approved input pins and the bounded session
// history. Use Terminal before launching another independent check.
func Load(root, sessionPath string, pins Pins) (Session, error) {
	v, e := verifyInputs(root, sessionPath, pins)
	if e != nil {
		return Session{}, e
	}
	s, _, _, e := readSession(v)
	return s, e
}

// Advance accepts one fresh, already performed verification from the trusted
// caller, and atomically persists the next advisory decision. It executes no
// target commands. Concurrent updates through this API are serialized by an
// exclusive lock and the old session identity is checked before replacement.
func Advance(root, sessionPath string, pins Pins, result CheckResult) (Decision, error) {
	if result.SessionID == "" || result.ExpectedChecks == nil {
		return Decision{}, errors.New("révision de session requise pour enregistrer un contrôle")
	}
	v, e := verifyInputs(root, sessionPath, pins)
	if e != nil {
		return Decision{}, e
	}
	lock, e := acquire(v)
	if e != nil {
		return Decision{}, e
	}
	defer lock.release()
	s, old, info, e := readSession(v)
	if e != nil {
		return Decision{}, e
	}
	next, decision, e := Evaluate(s, result)
	if e != nil {
		return Decision{}, e
	}
	// Check the approved bytes again and fail closed if they were replaced
	// while computing the next state. No reference is derived from HEAD.
	now, e := verifyInputs(root, sessionPath, pins)
	if e != nil || now.pins != v.pins || !os.SameFile(now.parentInfo, v.parentInfo) {
		return Decision{}, errors.New("configuration ou dossier modifié pendant le contrôle")
	}
	if e = replace(v, next, old, info); e != nil {
		return Decision{}, e
	}
	return decision, nil
}

func verifyInputs(root, sessionPath string, pins Pins) (verified, error) {
	var v verified
	pins = normalizePins(pins)
	if !validPins(pins) {
		return v, errors.New("références de session invalides")
	}
	root, e := filepath.Abs(root)
	if e != nil {
		return v, e
	}
	root, e = filepath.EvalSymlinks(root)
	if e != nil {
		return v, errors.New("projet indisponible")
	}
	info, e := os.Stat(root)
	if e != nil || !info.IsDir() || filepath.Dir(root) == root {
		return v, errors.New("dossier de projet invalide")
	}
	if !canonicalPath(sessionPath) || !strings.EqualFold(filepath.Ext(sessionPath), ".json") {
		return v, errors.New("chemin absolu canonique de session JSON requis")
	}
	parent := filepath.Dir(sessionPath)
	pinfo, e := canonicalDirectory(parent)
	if e != nil {
		return v, e
	}
	roots := []os.FileInfo{info}
	manifest, e := readPinnedExternal(pins.ApprovalPath, pins.ApprovalSHA256, roots)
	if e != nil {
		return v, errors.New("manifeste approuvé non vérifiable")
	}
	switch pins.Kind {
	case "architecture":
		var list []approvalEntry
		if e = strictJSON(manifest, &list); e != nil || len(list) == 0 || len(list) > 12 {
			return v, errors.New("liste d'approbations invalide")
		}
		found := false
		allPaths := map[string]bool{}
		for _, a := range list {
			if !commitPattern.MatchString(a.Base) || !shaPattern.MatchString(a.Digest) || !canonicalPath(a.Project) || !canonicalPath(a.Policy) {
				return v, errors.New("entrée d'approbation invalide")
			}
			ap, e := canonicalDirectory(a.Project)
			if e != nil {
				return v, errors.New("projet approuvé indisponible")
			}
			// Reject two manifest entries pointing to the same directory,
			// even under different filesystem spellings.
			for previous := range allPaths {
				pi, err := os.Stat(previous)
				if err != nil || os.SameFile(pi, ap) {
					return v, errors.New("projet approuvé dupliqué ou indisponible")
				}
			}
			allPaths[a.Project] = true
			if !os.SameFile(ap, info) {
				roots = append(roots, ap)
			}
			if os.SameFile(ap, info) {
				if found || a.Base != pins.BaseCommit || a.Digest != pins.PolicySHA256 || !samePath(a.Policy, pins.PolicyPath) {
					return v, errors.New("références différentes de l'approbation")
				}
				found = true
			}
		}
		if !found {
			return v, errors.New("projet absent de l'approbation")
		}
		// All trust files remain outside every selected checkout, not only
		// outside the project for which this session is being created.
		if _, e = readPinnedExternal(pins.ApprovalPath, pins.ApprovalSHA256, roots); e != nil {
			return v, e
		}
		for _, a := range list {
			if _, e = readPinnedExternal(a.Policy, a.Digest, roots); e != nil {
				return v, errors.New("politique approuvée non vérifiable")
			}
		}
		policy, e := readPinnedExternal(pins.PolicyPath, pins.PolicySHA256, roots)
		if e != nil {
			return v, e
		}
		parsed, e := config.ParseArchitecturePolicy(policy)
		if e != nil || !parsed.RequireCoverage {
			return v, errors.New("politique approuvée invalide")
		}
	case "gate":
		// Reuse gate's manifest and trusted-input validation. Load only
		// reads and validates these bytes; it never runs a gate check.
		plan, e := gate.Load(root, pins.ApprovalPath, pins.ApprovalSHA256)
		if e != nil || len(plan.Inputs) < 2 || plan.Manifest.BaseCommit != pins.BaseCommit ||
			plan.Manifest.ArchitectureSHA256 != pins.PolicySHA256 ||
			!samePath(plan.Inputs[1].Path, pins.PolicyPath) {
			return v, errors.New("contrat de porte approuvé non vérifiable")
		}
		for _, input := range plan.Inputs {
			if _, e = readPinnedExternal(input.Path, input.SHA256, roots); e != nil {
				return v, errors.New("entrée de porte non vérifiable")
			}
			if samePath(input.Path, sessionPath) {
				return v, errors.New("session confondue avec une entrée approuvée")
			}
		}
	default:
		return v, errors.New("type de session invalide")
	}
	if !outsideRoots(parent, roots) {
		return v, errors.New("session située dans un projet candidat")
	}
	if samePath(sessionPath, pins.PolicyPath) || samePath(sessionPath, pins.ApprovalPath) {
		return v, errors.New("session confondue avec les références approuvées")
	}
	if _, e = readPinnedExternal(pins.PolicyPath, pins.PolicySHA256, roots); e != nil {
		return v, e
	}
	return verified{root: root, sessionPath: sessionPath, parentInfo: pinfo, pins: pins}, nil
}
func canonicalPath(p string) bool {
	if p == "" || !filepath.IsAbs(p) || filepath.Clean(p) != p || strings.ContainsAny(p, "\x00\r\n") {
		return false
	}
	if runtime.GOOS == "windows" && strings.Contains(strings.TrimPrefix(p, filepath.VolumeName(p)), ":") {
		return false
	}
	return true
}
func samePath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}
func canonicalDirectory(p string) (os.FileInfo, error) {
	if !canonicalPath(p) {
		return nil, errors.New("dossier absolu canonique requis")
	}
	real, e := filepath.EvalSymlinks(p)
	if e != nil || !samePath(real, p) {
		return nil, errors.New("dossier lié ou indisponible")
	}
	info, e := os.Stat(p)
	if e != nil || !info.IsDir() {
		return nil, errors.New("dossier indisponible")
	}
	return info, nil
}
func outsideRoots(parent string, roots []os.FileInfo) bool {
	for dir := parent; ; dir = filepath.Dir(dir) {
		info, e := os.Stat(dir)
		if e != nil {
			return false
		}
		for _, root := range roots {
			if os.SameFile(info, root) {
				return false
			}
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	return true
}

func readRegular(p string, limit int64) ([]byte, os.FileInfo, error) {
	if !canonicalPath(p) {
		return nil, nil, errors.New("chemin non canonique")
	}
	real, e := filepath.EvalSymlinks(p)
	if e != nil || !samePath(real, p) {
		return nil, nil, errors.New("fichier lié ou indisponible")
	}
	st, e := os.Lstat(p)
	if e != nil || !st.Mode().IsRegular() || st.Size() > limit {
		return nil, nil, errors.New("fichier ordinaire de taille limitée requis")
	}
	f, e := os.Open(p)
	if e != nil {
		return nil, nil, e
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || !info.Mode().IsRegular() || !os.SameFile(st, info) || info.Size() != st.Size() {
		return nil, nil, errors.New("fichier remplacé")
	}
	raw, e := io.ReadAll(io.LimitReader(f, limit+1))
	if e != nil || int64(len(raw)) != info.Size() || int64(len(raw)) > limit {
		return nil, nil, errors.New("fichier illisible ou instable")
	}
	after, e := os.Lstat(p)
	if e != nil || !after.Mode().IsRegular() || !os.SameFile(info, after) || after.Size() != info.Size() || !after.ModTime().Equal(info.ModTime()) {
		return nil, nil, errors.New("fichier modifié")
	}
	real, e = filepath.EvalSymlinks(p)
	if e != nil || !samePath(real, p) {
		return nil, nil, errors.New("chemin modifié")
	}
	return raw, info, nil
}
func readPinnedExternal(p, digest string, roots []os.FileInfo) ([]byte, error) {
	if !canonicalPath(p) || !outsideRoots(filepath.Dir(p), roots) {
		return nil, errors.New("fichier approuvé dans un projet ou non canonique")
	}
	raw, _, e := readRegular(p, maxTrustedBytes)
	if e != nil || hash(raw) != digest {
		return nil, errors.New("empreinte approuvée non vérifiable")
	}
	return raw, nil
}
func hash(raw []byte) string { return fmt.Sprintf("%x", sha256.Sum256(raw)) }
func strictJSON(raw []byte, out any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if e := dec.Decode(out); e != nil {
		return e
	}
	if dec.Decode(new(any)) != io.EOF {
		return errors.New("données supplémentaires")
	}
	return nil
}

func encode(s Session) ([]byte, error) {
	if e := validateSession(s); e != nil {
		return nil, e
	}
	raw, e := json.Marshal(s)
	if e != nil {
		return nil, e
	}
	out, e := json.Marshal(envelope{Session: s, Integrity: hash(raw)})
	if e != nil {
		return nil, e
	}
	if len(out)+1 > maxSessionBytes {
		return nil, errors.New("session trop volumineuse")
	}
	return append(out, '\n'), nil
}
func readSession(v verified) (Session, []byte, os.FileInfo, error) {
	raw, info, e := readRegular(v.sessionPath, maxSessionBytes)
	if e != nil {
		return Session{}, nil, nil, e
	}
	var env envelope
	if e = strictJSON(raw, &env); e != nil {
		return Session{}, nil, nil, errors.New("fichier de session invalide")
	}
	if env.Session.Pins != v.pins || !samePath(env.Session.Project, v.root) {
		return Session{}, nil, nil, errors.New("session associée à un autre projet ou d'autres références")
	}
	expected, e := encode(env.Session)
	if e != nil || !bytes.Equal(raw, expected) {
		return Session{}, nil, nil, errors.New("intégrité ou historique de session invalide")
	}
	return env.Session, raw, info, nil
}

type sessionLock struct {
	path string
	info os.FileInfo
}

func acquire(v verified) (sessionLock, error) {
	if !validParent(v) {
		return sessionLock{}, errors.New("dossier de session remplacé")
	}
	p := v.sessionPath + ".lock"
	f, e := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return sessionLock{}, errors.New("session verrouillée ou dossier indisponible ; ne pas supprimer un verrou actif")
	}
	info, e := f.Stat()
	closeErr := f.Close()
	if e != nil || closeErr != nil || !validParent(v) {
		return sessionLock{}, errors.New("verrou non vérifiable")
	}
	return sessionLock{p, info}, nil
}
func (l sessionLock) release() {
	if info, e := os.Lstat(l.path); e == nil && info.Mode().IsRegular() && os.SameFile(info, l.info) {
		_ = os.Remove(l.path)
	}
}
func validParent(v verified) bool {
	info, e := canonicalDirectory(filepath.Dir(v.sessionPath))
	return e == nil && os.SameFile(info, v.parentInfo)
}

func writeTemp(v verified, raw []byte) (string, error) {
	if !validParent(v) {
		return "", errors.New("dossier de session remplacé")
	}
	f, e := os.CreateTemp(filepath.Dir(v.sessionPath), ".devdoctor-session-*")
	if e != nil {
		return "", e
	}
	p := f.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(p)
		}
	}()
	n, e := f.Write(raw)
	if e != nil || n != len(raw) {
		_ = f.Close()
		return "", errors.New("écriture de session incomplète")
	}
	if e = f.Sync(); e != nil {
		_ = f.Close()
		return "", e
	}
	if e = f.Close(); e != nil {
		return "", e
	}
	ok = true
	return p, nil
}
func writeNew(v verified, s Session) error {
	raw, e := encode(s)
	if e != nil {
		return e
	}
	tmp, e := writeTemp(v, raw)
	if e != nil {
		return e
	}
	defer os.Remove(tmp)
	if !validParent(v) {
		return errors.New("dossier de session remplacé")
	}
	// Link a fully written regular file under a new name. This is an
	// exclusive publication, unlike Rename which could replace an old
	// session. Filesystems without safe hardlinks fail rather than weaken it.
	if e = os.Link(tmp, v.sessionPath); e != nil {
		return errors.New("impossible de créer atomiquement la session sans écraser")
	}
	return verifyWritten(v, raw)
}
func replace(v verified, s Session, old []byte, identity os.FileInfo) error {
	raw, e := encode(s)
	if e != nil {
		return e
	}
	tmp, e := writeTemp(v, raw)
	if e != nil {
		return e
	}
	defer os.Remove(tmp)
	if !validParent(v) {
		return errors.New("dossier de session remplacé")
	}
	cur, info, e := readRegular(v.sessionPath, maxSessionBytes)
	if e != nil || !os.SameFile(info, identity) || !bytes.Equal(cur, old) {
		return errors.New("session modifiée concurremment ; aucun écrasement")
	}
	if e = os.Rename(tmp, v.sessionPath); e != nil {
		return errors.New("mise à jour atomique de session impossible")
	}
	return verifyWritten(v, raw)
}
func verifyWritten(v verified, expected []byte) error {
	raw, _, e := readRegular(v.sessionPath, maxSessionBytes)
	if e != nil || !validParent(v) || !bytes.Equal(raw, expected) {
		return errors.New("session enregistrée non vérifiable ; ne pas la poursuivre")
	}
	return nil
}
