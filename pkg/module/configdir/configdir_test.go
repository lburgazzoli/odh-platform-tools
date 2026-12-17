package configdir

import (
	"os"
	"path/filepath"
	"testing"

	. "github.com/onsi/gomega"
)

func TestResolveUsesConventionalFiles(t *testing.T) {
	dir := t.TempDir()
	g := NewWithT(t)
	g.Expect(os.WriteFile(filepath.Join(dir, InstanceFile), []byte("instance"), 0o600)).To(Succeed())
	g.Expect(os.WriteFile(filepath.Join(dir, RelatedImagesFile), []byte("images"), 0o600)).To(Succeed())
	g.Expect(os.WriteFile(filepath.Join(dir, DependenciesFile), []byte("dependencies"), 0o600)).To(Succeed())

	paths := Resolve(dir, "", "", "", "", "")
	g.Expect(paths.DefinitionFile).To(Equal(filepath.Join(dir, DefinitionFile)))
	g.Expect(paths.InstanceFile).To(Equal(filepath.Join(dir, InstanceFile)))
	g.Expect(paths.RelatedImagesFile).To(Equal(filepath.Join(dir, RelatedImagesFile)))
	g.Expect(paths.NudgeFile).To(BeEmpty())
	g.Expect(paths.DependenciesFile).To(Equal(filepath.Join(dir, DependenciesFile)))
}

func TestResolveExplicitPathsOverrideDirectory(t *testing.T) {
	g := NewWithT(t)
	paths := Resolve("l3", "definition.yaml", "fixture.yaml", "images.yaml", "nudge.yaml", "dependencies.yaml")
	g.Expect(paths.DefinitionFile).To(Equal("definition.yaml"))
	g.Expect(paths.InstanceFile).To(Equal("fixture.yaml"))
	g.Expect(paths.RelatedImagesFile).To(Equal("images.yaml"))
	g.Expect(paths.NudgeFile).To(Equal("nudge.yaml"))
	g.Expect(paths.DependenciesFile).To(Equal("dependencies.yaml"))
}
