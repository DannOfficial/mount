package core

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// projectRoots are the top-level directories whose source files may be browsed
// and edited through the admin dashboard code editor.
var projectRoots = []string{"plugins", "core", "lib", "commands", "database"}

// rootFiles are individual files at the project root that may be edited.
var rootFiles = map[string]bool{"main.go": true, "go.mod": true, "go.sum": true}

// projectRoot returns the directory that holds the editable source tree. It
// prefers the executable's directory (so the editor works regardless of the
// process working directory, e.g. when launched by a service), then its parent
// (binary placed in a bin/ subdir), and finally the current working directory.
func projectRoot() string {
	candidates := []string{}
	if exe, err := os.Executable(); err == nil {
		d := filepath.Dir(exe)
		candidates = append(candidates, d, filepath.Dir(d))
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates, wd)
	}
	for _, c := range candidates {
		if c != "" && isProjectDir(c) {
			return c
		}
	}
	if len(candidates) > 0 {
		return candidates[0]
	}
	return "."
}

// isProjectDir reports whether d contains any of the allowed project roots.
func isProjectDir(d string) bool {
	for _, root := range projectRoots {
		if info, err := os.Stat(filepath.Join(d, root)); err == nil && info.IsDir() {
			return true
		}
	}
	return false
}

// safeProjectPath resolves a relative path against the project root and ensures
// it stays within an allowed project root (no traversal outside
// plugins/core/lib/commands/database or the whitelisted root files).
func safeProjectPath(rel string) (string, error) {
	rel = strings.TrimSpace(rel)
	rel = filepath.Clean(rel)
	if rel == "" || rel == "." {
		return "", errors.New("path kosong")
	}
	if strings.HasPrefix(rel, "..") || strings.Contains(rel, string(filepath.Separator)+"..") {
		return "", errors.New("path tidak boleh keluar dari root proyek")
	}
	root := projectRoot()
	// Root file?
	base := filepath.Base(rel)
	dir := filepath.Dir(rel)
	if dir == "." && rootFiles[base] {
		return filepath.Join(root, base), nil
	}
	// Must live under one of the allowed roots.
	for _, sub := range projectRoots {
		if rel == sub || strings.HasPrefix(rel, sub+string(filepath.Separator)) {
			return filepath.Join(root, rel), nil
		}
	}
	return "", errors.New("path di luar direktori yang diizinkan (plugins/core/lib/commands/database)")
}

// listProjectFiles returns every .go file (plus main.go and go.mod) under the
// allowed project roots, as paths relative to the project root, sorted
// alphabetically.
func listProjectFiles() []string {
	root := projectRoot()
	var out []string
	for _, sub := range projectRoots {
		base := filepath.Join(root, sub)
		info, err := os.Stat(base)
		if err != nil || !info.IsDir() {
			continue
		}
		_ = filepath.WalkDir(base, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if strings.HasSuffix(path, ".go") {
				if rel, err := filepath.Rel(root, path); err == nil {
					out = append(out, filepath.ToSlash(rel))
				}
			}
			return nil
		})
	}
	for f := range rootFiles {
		if _, err := os.Stat(filepath.Join(root, f)); err == nil {
			out = append(out, f)
		}
	}
	sort.Strings(out)
	return out
}

// editorHTML is a standalone, responsive code-editor page served at /editor.
// It lists every editable source file and lets the admin read + write its
// content. Writing does not auto-reload the running process; use the existing
// plugin-reload endpoint afterward.
const editorHTML = `<!doctype html>
<html lang="id">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>MountBot — Code Editor</title>
<style>
:root{--bg:#0f1115;--panel:#171a21;--ink:#e6e6e6;--mut:#8a93a3;--acc:#5b8cff;--ok:#3ecf8e;--err:#ff6b6b}
*{box-sizing:border-box}
body{margin:0;font:15px/1.5 ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;background:var(--bg);color:var(--ink)}
header{padding:12px 16px;background:var(--panel);border-bottom:1px solid #23262f;display:flex;flex-wrap:wrap;gap:8px;align-items:center}
header a{color:var(--acc);text-decoration:none}
header h1{font-size:1rem;margin:0 auto 0 0;font-weight:600}
.wrap{display:flex;min-height:calc(100vh - 50px);flex-direction:column}
.sidebar{background:var(--panel);border-right:1px solid #23262f;padding:10px;overflow:auto;max-height:40vh}
.sidebar h2{font-size:.8rem;color:var(--mut);margin:0 0 8px;text-transform:uppercase;letter-spacing:.05em}
.sidebar ul{list-style:none;margin:0;padding:0}
.sidebar li{padding:5px 8px;border-radius:6px;cursor:pointer;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;font-size:.85rem}
.sidebar li:hover{background:#1f232c}
.sidebar li.active{background:#22304a;color:#fff}
.main{flex:1;display:flex;flex-direction:column;min-width:0}
.toolbar{padding:8px 12px;background:var(--panel);border-bottom:1px solid #23262f;display:flex;gap:8px;align-items:center;flex-wrap:wrap}
.toolbar .path{color:var(--mut);font-size:.85rem;word-break:break-all;flex:1}
button{background:#22304a;color:var(--ink);border:1px solid #2c3140;border-radius:6px;padding:6px 12px;cursor:pointer;font-size:.85rem}
button:hover{background:#2a3a55}
button.primary{background:var(--acc);border-color:var(--acc);color:#fff}
button:disabled{opacity:.5;cursor:not-allowed}
#content{flex:1;width:100%;background:#0b0d12;color:#d6deeb;border:0;border-top:1px solid #23262f;padding:12px;font:14px/1.5 ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;resize:none;min-height:50vh;tab-size:4}
.toast{position:fixed;bottom:16px;right:16px;padding:10px 14px;border-radius:8px;background:#222;color:#fff;font-size:.85rem;opacity:0;transition:opacity .2s}
.toast.show{opacity:1}
.toast.ok{background:var(--ok);color:#06210f}
.toast.err{background:var(--err)}
@media(min-width:768px){.wrap{flex-direction:row}.sidebar{max-height:none;width:260px;flex-shrink:0}}
</style>
</head>
<body>
<header><h1>Code Editor</h1><a href="/">Dashboard</a></header>
<div class="wrap">
  <aside class="sidebar"><h2>Files</h2><ul id="files"></ul></aside>
  <section class="main">
    <div class="toolbar"><span class="path" id="path">pilih file…</span><button id="save" class="primary" disabled>Save</button><button id="reload">Reload registry</button></div>
    <textarea id="content" spellcheck="false" placeholder="Pilih file dari daftar untuk membuka…"></textarea>
  </section>
</div>
<div class="toast" id="toast"></div>
<script>
const $=s=>document.querySelector(s);let current='',dirty=false;
function toast(msg,ok){const t=$('#toast');t.textContent=msg;t.className='toast show '+(ok?'ok':'err');setTimeout(()=>t.className='toast',1800)}
async function api(u,opts){const r=await fetch(u,opts);const d=await r.json().catch(()=>({}));if(!r.ok)throw new Error(d.error||('HTTP '+r.status));return d}
async function loadFiles(){const d=await api('/api/files');const ul=$('#files');ul.innerHTML='';(d.files||[]).forEach(f=>{const li=document.createElement('li');li.textContent=f;li.dataset.path=f;li.onclick=()=>openFile(f,li);ul.appendChild(li)})}
async function openFile(path,li){try{const d=await api('/api/files?path='+encodeURIComponent(path));current=path;$('#path').textContent=path;$('#content').value=d.content||'';$('#save').disabled=false;dirty=false;[...$('#files').children].forEach(x=>x.classList.remove('active'));li&&li.classList.add('active')}catch(e){toast(e.message,false)}}
$('#save').onclick=async()=>{if(!current)return;try{await api('/api/files',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({path:current,content:$('#content').value})});dirty=false;toast('Tersimpan',true)}catch(e){toast(e.message,false)}};
$('#content').oninput=()=>{dirty=true};
$('#reload').onclick=async()=>{try{await api('/api/plugins/reload',{method:'POST'});toast('Registry dimuat ulang',true)}catch(e){toast(e.message,false)}};
window.addEventListener('beforeunload',e=>{if(dirty){e.preventDefault();e.returnValue=''}});
loadFiles().catch(e=>toast(e.message,false));
</script>
</body>
</html>`
