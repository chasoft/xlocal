package vitecfg

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/peterldowns/testy/assert"
)

func TestPatchViteNoServerBlock(t *testing.T) {
	t.Parallel()

	src := `import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

export default defineConfig({
  plugins: [react()],
});
`
	res, err := PatchContent(src, "anh.go")
	assert.NoError(t, err)
	assert.True(t, res.Changed)
	assert.False(t, res.AlreadyAllowed)
	assert.True(t, strings.Contains(res.NewContent, "server: {\n    allowedHosts: ['anh.go'],\n  },"))
	assert.True(t, strings.Contains(res.NewContent, "plugins: [react()],"))

	// Idempotent second run
	res2, err := PatchContent(res.NewContent, "anh.go")
	assert.NoError(t, err)
	assert.False(t, res2.Changed)
	assert.True(t, res2.AlreadyAllowed)
}

func TestPatchViteExistingServerNoAllowedHosts(t *testing.T) {
	t.Parallel()

	src := `import { defineConfig } from "vite";

export default defineConfig({
  server: {
    port: 5173,
    host: true,
  },
});
`
	res, err := PatchContent(src, "dev.go")
	assert.NoError(t, err)
	assert.True(t, res.Changed)
	assert.True(t, strings.Contains(res.NewContent, `allowedHosts: ["dev.go"],`))
	assert.True(t, strings.Contains(res.NewContent, "port: 5173,"))
}

func TestPatchExistingAllowedHostsSingleAndMultiLine(t *testing.T) {
	t.Parallel()

	single := `export default defineConfig({
  server: { allowedHosts: ['foo.test'] },
});
`
	res, err := PatchContent(single, "anh.go")
	assert.NoError(t, err)
	assert.True(t, res.Changed)
	assert.True(t, strings.Contains(res.NewContent, `allowedHosts: ['foo.test', 'anh.go']`))

	multi := `export default defineConfig({
  server: {
    allowedHosts: [
      'foo.test',
      'bar.test',
    ],
  },
});
`
	res2, err := PatchContent(multi, "anh.go")
	assert.NoError(t, err)
	assert.True(t, res2.Changed)
	assert.True(t, strings.Contains(res2.NewContent, "'bar.test',\n      'anh.go',"))
}

func TestPatchAlreadyAllowedByWildcardOrTrue(t *testing.T) {
	t.Parallel()

	withTrue := `export default defineConfig({
  server: { allowedHosts: true },
});
`
	res, err := PatchContent(withTrue, "anh.go")
	assert.NoError(t, err)
	assert.False(t, res.Changed)
	assert.True(t, res.AlreadyAllowed)

	withWildcard := `export default defineConfig({
  server: { allowedHosts: ['.go'] },
});
`
	res2, err := PatchContent(withWildcard, "anh.go")
	assert.NoError(t, err)
	assert.False(t, res2.Changed)
	assert.True(t, res2.AlreadyAllowed)
}

func TestPatchAstroConfigTopLevelServer(t *testing.T) {
	t.Parallel()

	src := `import { defineConfig } from 'astro/config';
import svelte from '@astrojs/svelte';

export default defineConfig({
  integrations: [svelte()],
  vite: {
    css: { devSourcemap: true },
  },
});
`
	res, err := PatchContent(src, "anh.go")
	assert.NoError(t, err)
	assert.True(t, res.Changed)
	assert.True(t, strings.Contains(res.NewContent, "server: {\n    allowedHosts: ['anh.go'],\n  },"))
	// Ensure vite block remained intact
	assert.True(t, strings.Contains(res.NewContent, "css: { devSourcemap: true },"))
}

func TestPatchArrowFunctionConfigAndVariableConfig(t *testing.T) {
	t.Parallel()

	arrow := `export default defineConfig(({ mode }) => ({
  plugins: [],
}));
`
	res, err := PatchContent(arrow, "app.test")
	assert.NoError(t, err)
	assert.True(t, res.Changed)
	assert.True(t, strings.Contains(res.NewContent, "allowedHosts: ['app.test']"))

	arrowBlock := `export default defineConfig(({ mode }) => {
  const port = 5173;
  return {
    server: { port },
  };
});
`
	res2, err := PatchContent(arrowBlock, "app.test")
	assert.NoError(t, err)
	assert.True(t, res2.Changed)
	assert.True(t, strings.Contains(res2.NewContent, "allowedHosts: ['app.test'], port"))

	varCfg := `const config: UserConfig = {
  plugins: [],
};

export default defineConfig(config);
`
	res3, err := PatchContent(varCfg, "app.test")
	assert.NoError(t, err)
	assert.True(t, res3.Changed)
	assert.True(t, strings.Contains(res3.NewContent, "allowedHosts: ['app.test']"))
}

func TestDetectRepoConfigs(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	// Create nested monorepo config
	webDir := filepath.Join(dir, "apps", "web")
	assert.NoError(t, os.MkdirAll(webDir, 0o755))
	vitePath := filepath.Join(webDir, "vite.config.ts")
	assert.NoError(t, os.WriteFile(vitePath, []byte("export default defineConfig({});\n"), 0o644))

	found, err := Detect(dir)
	assert.NoError(t, err)
	assert.Equal(t, 1, len(found))
	assert.Equal(t, KindVite, found[0].Kind)
	assert.Equal(t, filepath.Join("apps", "web", "vite.config.ts"), found[0].RelPath)

	// Root astro.config.mjs takes priority over nested scan
	astroPath := filepath.Join(dir, "astro.config.mjs")
	assert.NoError(t, os.WriteFile(astroPath, []byte("export default defineConfig({});\n"), 0o644))

	found2, err := Detect(dir)
	assert.NoError(t, err)
	assert.Equal(t, 1, len(found2))
	assert.Equal(t, KindAstro, found2[0].Kind)
	assert.Equal(t, "astro.config.mjs", found2[0].RelPath)
}

func TestHostEntryFor(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "anh.go", HostEntryFor("anh.go", false))
	assert.Equal(t, ".go", HostEntryFor("anh.go", true))
	assert.Equal(t, ".test", HostEntryFor("api.myapp.test", true))
}

func TestFormatPreview(t *testing.T) {
	t.Parallel()

	oldSrc := "a\nb\nc\n"
	newSrc := "a\nX\nb\nc\n"
	diff := FormatPreview(oldSrc, newSrc)
	assert.True(t, strings.Contains(diff, "+ "))
	assert.True(t, strings.Contains(diff, "X"))
}

func TestInspectProject(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "My_Astro App")
	assert.NoError(t, os.MkdirAll(dir, 0o755))
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "astro.config.mjs"), []byte(`export default defineConfig({
  server: { port: 3512 },
});
`), 0o644))

	hint := InspectProject(dir)
	assert.Equal(t, "my-astro-app", hint.Slug)
	assert.Equal(t, "astro", hint.Framework)
	assert.Equal(t, 3512, hint.Port)
	assert.Equal(t, 1, len(hint.Configs))

	// Package.json dev script port fallback
	dir2 := filepath.Join(t.TempDir(), "web_app")
	assert.NoError(t, os.MkdirAll(dir2, 0o755))
	assert.NoError(t, os.WriteFile(filepath.Join(dir2, "package.json"), []byte(`{"scripts":{"dev":"vite --port 5179"},"devDependencies":{"vite":"^6.0.0"}}`), 0o644))
	hint2 := InspectProject(dir2)
	assert.Equal(t, "web-app", hint2.Slug)
	assert.Equal(t, "vite", hint2.Framework)
	assert.Equal(t, 5179, hint2.Port)
}
