package studio

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

// Prompt input is deliberately bounded and contains only literal values.
// Neither the setup process nor the web server evaluates shell commands.
func Setup(ctx context.Context, input io.Reader, output io.Writer) error {
	if input == nil {
		return fmt.Errorf("terminal requis")
	}
	if f, ok := input.(*os.File); ok {
		if info, e := f.Stat(); e != nil || info.Mode()&os.ModeCharDevice == 0 {
			return fmt.Errorf("ouvrez un terminal interactif ; aucune approbation depuis un fichier ou un pipe")
		}
	}
	reader := bufio.NewScanner(input)
	reader.Buffer(make([]byte, 4096), 8192)
	prompt := func(label string) (string, error) {
		if _, e := fmt.Fprint(output, label); e != nil {
			return "", fmt.Errorf("terminal indisponible")
		}
		if !reader.Scan() {
			return "", fmt.Errorf("saisie interrompue ; aucune approbation enregistrée")
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		s := strings.TrimSpace(reader.Text())
		if strings.IndexFunc(s, unicode.IsControl) >= 0 {
			return "", fmt.Errorf("saisie invalide")
		}
		return s, nil
	}
	fmt.Fprintln(output, localized(english(ctx), "DevDoctor Studio | Configuration de confiance\nFrom Volcano Tech\nChoisissez des dépôts Git de test et des règles déjà relues, conservées hors de ces dépôts. L'assistant ne choisit jamais le commit de référence à votre place.", "DevDoctor Studio | Trusted configuration\nFrom Volcano Tech\nSelect test repositories and reviewed rules stored outside the repositories. Choose your own baseline commit."))
	var roots []string
	for len(roots) < maxStudioProjects {
		label := localized(english(ctx), "Dossier absolu du projet (Entrée pour terminer la liste) : ", "Absolute project directory (press Enter to finish the list) · ")
		v, e := prompt(label)
		if e != nil {
			return e
		}
		if v == "" {
			break
		}
		v = unquotePath(v)
		if !filepath.IsAbs(v) {
			return fmt.Errorf("chemin de projet absolu requis")
		}
		roots = append(roots, v)
	}
	c, e := newCatalog(roots)
	if e != nil {
		return fmt.Errorf("liste des projets invalide")
	}
	entries := make([]approval, 0, len(roots))
	for _, p := range c.roots {
		fmt.Fprintf(output, localized(english(ctx), "\nProjet : %q\n", "\nProject · %q\n"), p.root)
		policy, e := prompt(localized(english(ctx), "Chemin absolu du YAML d'architecture déjà relu : ", "Absolute path to the reviewed architecture YAML · "))
		if e != nil {
			return e
		}
		policy = unquotePath(policy)
		data, e := c.readExternal(policy)
		if e != nil {
			return fmt.Errorf("politique non lisible, non canonique ou située dans un projet")
		}
		pol, e := config.ParseArchitecturePolicy(data)
		if e != nil || !pol.RequireCoverage {
			return fmt.Errorf("politique invalide ou couverture requise absente")
		}
		base, e := prompt(localized(english(ctx), "Commit Git COMPLET approuvé par le responsable (pas HEAD ni un nom de branche) : ", "Full Git commit approved by the owner (not HEAD or a branch name) · "))
		if e != nil {
			return e
		}
		if !commitPattern.MatchString(base) {
			return fmt.Errorf("commit complet en minuscules requis")
		}
		refCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		e = architecture.ValidateReference(refCtx, p.root, base)
		cancel()
		if e != nil {
			return fmt.Errorf("référence Git non vérifiable pour ce projet")
		}
		entries = append(entries, approval{Project: p.root, Base: base, Policy: policy, Digest: fmt.Sprintf("%x", sha256.Sum256(data))})
	}
	dest, e := prompt(localized(english(ctx), "\nChemin absolu du NOUVEAU fichier d'approbation JSON (dossier privé existant hors dépôts) : ", "\nAbsolute path to a NEW approval JSON file in an existing private folder outside repositories · "))
	if e != nil {
		return e
	}
	dest = unquotePath(dest)
	if e = c.checkNewManifest(dest); e != nil {
		return e
	}
	var recap strings.Builder
	fmt.Fprintln(&recap, localized(english(ctx), "\nRécapitulatif à approuver (aucun fichier n'a été créé) :", "\nReview before approval. No files have been created."))
	for _, a := range entries {
		fmt.Fprintf(&recap, localized(english(ctx), "Projet : %q\nPolitique : %q\nCommit : %s\nEmpreinte : %s\n\n", "Project · %q\nPolicy · %q\nCommit · %s\nDigest · %s\n\n"), a.Project, a.Policy, a.Base, a.Digest)
	}
	fmt.Fprintf(&recap, localized(english(ctx), "Nouveau fichier : %q\n", "New file · %q\n"), dest)
	fmt.Fprintln(&recap, localized(english(ctx), "L'approbation autorise une comparaison statique ; elle ne certifie pas le métier. Ne laissez pas un agent modifier ces références pour masquer des erreurs.", "Approval authorizes static comparison only. It cannot certify business behavior. Never let agents change these references to conceal errors."))
	if _, e = io.WriteString(output, recap.String()); e != nil {
		return fmt.Errorf("récapitulatif non affiché ; aucun fichier créé")
	}
	consent, e := prompt(localized(english(ctx), "Tapez APPROUVER pour enregistrer, ou toute autre réponse pour annuler : ", "Type APPROUVER to save. Any other answer cancels · "))
	if e != nil {
		return e
	}
	if consent != "APPROUVER" {
		return fmt.Errorf("configuration annulée ; aucun fichier créé")
	}
	for _, p := range c.roots {
		if !p.valid() {
			return fmt.Errorf("projet déplacé ; recommencez")
		}
	}
	if e = c.applyApprovals(entries); e != nil {
		return fmt.Errorf("politique modifiée depuis le récapitulatif")
	}
	if e = c.checkNewManifest(dest); e != nil {
		return e
	}
	data, e := json.MarshalIndent(entries, "", "  ")
	if e != nil {
		return e
	}
	data = append(data, '\n')
	if len(data) > maxApprovedFile {
		return fmt.Errorf("fichier d'approbation trop volumineux")
	}
	f, e := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return fmt.Errorf("impossible de créer le nouveau fichier (aucun écrasement)")
	}
	n, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil || n != len(data) {
		return fmt.Errorf("écriture incomplète ; ne pas utiliser ce fichier")
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	verified, e := c.readExternal(dest)
	if e != nil || fmt.Sprintf("%x", sha256.Sum256(verified)) != digest {
		return fmt.Errorf("fichier créé non vérifiable ; ne pas l'utiliser")
	}
	fmt.Fprintf(output, localized(english(ctx), "\nEnregistré. SHA-256 : %s\nConservez cette empreinte hors des projets. Pour ouvrir à nouveau le Studio, utilisez :\n%s studio-open %s %s\n", "\nSaved. SHA-256 · %s\nStore this digest outside the projects. To reopen Studio, run\n%s studio-open %s %s\n"), digest, binaryExample(), quoteShell(dest), digest)
	fmt.Fprintln(output, localized(english(ctx), "Pour votre agent, choisissez la commande du projet concerné :", "For the agent, use the command for the selected project."))
	for _, entry := range entries {
		fmt.Fprintf(output, "%s --project %s --format agent-json architecture review-approved %s %s\n", binaryExample(), quoteShell(entry.Project), quoteShell(dest), digest)
	}
	return nil
}

func unquotePath(v string) string {
	if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
		return v[1 : len(v)-1]
	}
	return v
}
func binaryExample() string {
	path, e := os.Executable()
	if e == nil && filepath.IsAbs(path) {
		if runtime.GOOS == "windows" {
			return "& " + quoteShell(path)
		}
		return quoteShell(path)
	}
	if runtime.GOOS == "windows" {
		return `.\devdoctor.exe`
	}
	return "./devdoctor"
}
func quoteShell(v string) string {
	if runtime.GOOS == "windows" {
		return "'" + strings.ReplaceAll(v, "'", "''") + "'"
	}
	return "'" + strings.ReplaceAll(v, "'", "'\\''") + "'"
}
func (c *projectCatalog) checkNewManifest(path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || !strings.EqualFold(filepath.Ext(path), ".json") || (runtime.GOOS == "windows" && strings.Contains(strings.TrimPrefix(path, filepath.VolumeName(path)), ":")) {
		return fmt.Errorf("chemin absolu canonique et extension JSON requis")
	}
	parent := filepath.Dir(path)
	canonical, e := filepath.EvalSymlinks(parent)
	if e != nil || canonical != parent || !c.externalPath(path) {
		return fmt.Errorf("dossier du fichier indisponible, lié ou dans un projet")
	}
	if info, e := os.Stat(parent); e != nil || !info.IsDir() {
		return fmt.Errorf("dossier privé existant requis")
	}
	if _, e = os.Lstat(path); !os.IsNotExist(e) {
		return fmt.Errorf("fichier existant ou inaccessible ; aucun écrasement")
	}
	return nil
}

// Open a previously approved manifest selected by the owner. The supplied
// digest protects the entire list, not just the individual policy files.
func loadPinnedCatalog(manifest, digest string) (*projectCatalog, error) {
	if !digestPattern.MatchString(digest) {
		return nil, fmt.Errorf("empreinte du fichier d'approbation requise")
	}
	empty := &projectCatalog{}
	data, e := empty.readExternal(manifest)
	if e != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != digest {
		return nil, fmt.Errorf("fichier d'approbation non vérifiable")
	}
	entries, e := decodeApprovals(data)
	if e != nil {
		return nil, fmt.Errorf("fichier d'approbation invalide")
	}
	paths := make([]string, 0, len(entries))
	for _, a := range entries {
		if !filepath.IsAbs(a.Project) {
			return nil, fmt.Errorf("projet non absolu")
		}
		paths = append(paths, a.Project)
	}
	c, e := newCatalog(paths)
	if e != nil {
		return nil, fmt.Errorf("projets indisponibles")
	}
	// Check the manifest again against every newly identified candidate root.
	current, e := c.readExternal(manifest)
	if e != nil || fmt.Sprintf("%x", sha256.Sum256(current)) != digest {
		return nil, fmt.Errorf("fichier d'approbation hors confiance ou modifié")
	}
	if e = c.applyApprovals(entries); e != nil {
		return nil, fmt.Errorf("politiques approuvées non vérifiables")
	}
	return c, nil
}

func ServeApproved(ctx context.Context, manifest, digest string, output io.Writer) error {
	c, e := loadPinnedCatalog(manifest, digest)
	if e != nil {
		return e
	}
	return serveStudio(ctx, c.handler, output)
}

// ApprovedArchitecture exposes the same pins to the CLI agent path, never
// modifying the manifest, the baseline or the policy.
func ApprovedArchitecture(project, manifest, digest string) (base, policy, policyDigest string, err error) {
	c, e := loadPinnedCatalog(manifest, digest)
	if e != nil {
		return "", "", "", e
	}
	selected, e := newCatalog([]string{project})
	if e != nil {
		return "", "", "", e
	}
	if provider := os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE"); provider != "" && !c.providerOutside(provider) {
		return "", "", "", fmt.Errorf("fournisseur TypeScript dans un projet candidat")
	}
	for i, p := range c.roots {
		if os.SameFile(p.info, selected.roots[0].info) && p.valid() {
			a := c.approved[i]
			return a.Base, a.Policy, a.Digest, nil
		}
	}
	return "", "", "", fmt.Errorf("projet non approuvé")
}
