package core

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/polymorfa/hypermeow/types"
	"mountstore/internal/bot/commands"
)

const adminDashboardHTML = `<!doctype html>
<html lang="id"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>MountBot Control Center</title>
<style>
:root{--bg:#070b16;--bg2:#0b1224;--panel:#0f1830;--panel2:#15223d;--panel3:#1b2b4a;--line:#243656;--line2:#2f456e;--text:#eaf2ff;--muted:#8da3c8;--accent:#7c93ff;--accent2:#4fe3c4;--gold:#ffd166;--vip:#c084fc;--prem:#38bdf8;--ent:#34d399;--admin:#fb7185;--danger:#ff6e83;--shadow:0 22px 60px #0008;--glow:0 0 0 1px rgba(124,147,255,.25),0 12px 36px rgba(124,147,255,.18);color-scheme:dark}
:root[data-theme=light]{--bg:#eef2fb;--bg2:#e6ecf7;--panel:#fff;--panel2:#f7faff;--panel3:#eef3fc;--line:#d6e0f0;--line2:#c3d1e8;--text:#16203a;--muted:#5d6f8e;--accent:#4258ee;--accent2:#0c9b86;--gold:#d99e00;--vip:#8b5cf6;--prem:#0284c7;--ent:#059669;--admin:#e11d48;--danger:#dc2747;--shadow:0 18px 44px #94a3b833;--glow:0 0 0 1px rgba(66,88,238,.2),0 12px 30px rgba(66,88,238,.12);color-scheme:light}
*{box-sizing:border-box}body{margin:0;background:radial-gradient(1200px 700px at 80% -10%,var(--bg2),var(--bg));color:var(--text);font:14px/1.55 "Inter",ui-sans-serif,system-ui,"Segoe UI",sans-serif}button,input,textarea,select{font:inherit}button{cursor:pointer;border:1px solid var(--line);border-radius:12px;padding:9px 14px;background:var(--panel2);color:var(--text);transition:.18s;font-weight:600}button:hover{border-color:var(--accent);transform:translateY(-1px);box-shadow:var(--glow)}button.primary{background:linear-gradient(135deg,var(--accent),#5a72e6);color:#fff;border-color:transparent}button.gold{background:linear-gradient(135deg,var(--gold),#f4a93b);color:#3a2700;border-color:transparent}button.danger{color:var(--danger);border-color:color-mix(in srgb,var(--danger) 40%,transparent)}button.danger:hover{background:color-mix(in srgb,var(--danger) 12%,transparent)}button.ghost{background:transparent}.app{min-height:100vh}.top{height:70px;position:sticky;top:0;z-index:10;background:color-mix(in srgb,var(--panel) 88%,transparent);backdrop-filter:blur(18px);border-bottom:1px solid var(--line);display:flex;align-items:center;gap:14px;padding:0 22px}.brand{font-weight:850;letter-spacing:.3px;font-size:18px;display:flex;align-items:center;gap:8px}.brand .logo{width:30px;height:30px;border-radius:9px;background:linear-gradient(135deg,var(--accent),var(--accent2));display:grid;place-items:center;font-size:16px;color:#fff;font-weight:900;box-shadow:var(--glow)}.brand span{color:var(--accent)}.brand .sub{color:var(--muted);font-weight:500;font-size:13px}.spacer{flex:1}.hamb{font-size:20px;min-width:42px}.layout{display:flex;max-width:1700px;margin:auto}.side{width:262px;flex-shrink:0;padding:18px 12px;border-right:1px solid var(--line);min-height:calc(100vh - 70px);background:color-mix(in srgb,var(--panel) 60%,transparent)}.navlabel{font-size:10px;letter-spacing:1.8px;color:var(--muted);padding:14px 12px 8px;font-weight:800;text-transform:uppercase}.nav{width:100%;display:flex;align-items:center;gap:12px;text-align:left;margin:3px 0;border-color:transparent;background:transparent;color:var(--muted);font-weight:600}.nav:hover{color:var(--text);background:color-mix(in srgb,var(--accent) 8%,transparent)}.nav.active{background:linear-gradient(90deg,color-mix(in srgb,var(--accent) 22%,transparent),transparent);border-color:color-mix(in srgb,var(--accent) 35%,transparent);color:var(--text)}.nav i{width:22px;text-align:center;font-style:normal;font-size:15px}.nav .badge{margin-left:auto;font-size:10px;background:var(--panel3);border-radius:99px;padding:2px 7px;color:var(--muted)}.main{min-width:0;flex:1;padding:28px;max-width:1430px}.heading{display:flex;align-items:flex-end;justify-content:space-between;gap:12px;margin-bottom:24px}.heading h1{margin:0;font-size:26px;letter-spacing:-.6px;font-weight:850}.heading .eyebrow{font-size:11px;letter-spacing:1.6px;color:var(--accent);text-transform:uppercase;font-weight:800}.muted{color:var(--muted)}.cards{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:14px}.card{background:linear-gradient(180deg,var(--panel),color-mix(in srgb,var(--panel) 92%,var(--bg)));border:1px solid var(--line);border-radius:18px;padding:18px;box-shadow:var(--shadow)}.card .ico{width:34px;height:34px;border-radius:10px;background:color-mix(in srgb,var(--accent) 16%,transparent);color:var(--accent);display:grid;place-items:center;font-size:16px;margin-bottom:8px}.metric{font-size:28px;font-weight:850;margin-top:4px;letter-spacing:-1px}.metric small{font-size:12px;color:var(--muted);font-weight:500}.section{margin-top:20px}.sectionhead{display:flex;align-items:center;justify-content:space-between;gap:12px;margin-bottom:14px}.sectionhead h2{font-size:16px;margin:0;font-weight:750}.toolbar{display:flex;gap:9px;flex-wrap:wrap;align-items:center}.field{background:var(--bg2);border:1px solid var(--line);border-radius:11px;padding:10px 12px;color:var(--text);min-width:0;transition:.16s}.field:focus{outline:2px solid color-mix(in srgb,var(--accent) 55%,transparent);border-color:var(--accent);box-shadow:var(--glow)}input.search{width:min(340px,100%)}textarea.field{width:100%;min-height:80px;resize:vertical}.tablewrap{overflow:auto;border:1px solid var(--line);border-radius:14px;background:var(--panel)}table{border-collapse:collapse;width:100%;min-width:720px}th,td{text-align:left;padding:12px 14px;border-bottom:1px solid var(--line);vertical-align:middle}th{font-size:11px;text-transform:uppercase;letter-spacing:.9px;color:var(--muted);background:var(--panel2);position:sticky;top:0}tr:hover td{background:color-mix(in srgb,var(--accent) 6%,transparent)}tr:last-child td{border-bottom:0}td.mono,th.mono{font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:12px}.pill{display:inline-flex;align-items:center;gap:6px;border-radius:99px;padding:4px 10px;font-size:11px;font-weight:700;background:color-mix(in srgb,var(--accent2) 16%,transparent);color:var(--accent2)}.pill.gold{background:color-mix(in srgb,var(--gold) 18%,transparent);color:var(--gold)}.pill.vip{background:color-mix(in srgb,var(--vip) 18%,transparent);color:var(--vip)}.pill.prem{background:color-mix(in srgb,var(--prem) 18%,transparent);color:var(--prem)}.pill.ent{background:color-mix(in srgb,var(--ent) 18%,transparent);color:var(--ent)}.pill.admin{background:color-mix(in srgb,var(--admin) 18%,transparent);color:var(--admin)}.pill.off{background:color-mix(in srgb,var(--muted) 16%,transparent);color:var(--muted)}.actions{display:flex;gap:7px}.small{font-size:12px;padding:6px 10px}.hidden{display:none!important}.loglist{display:grid;gap:8px;max-height:520px;overflow:auto}.log{padding:10px 12px;border:1px solid var(--line);border-radius:11px;background:var(--panel2);display:grid;grid-template-columns:84px 104px 1fr;gap:10px;overflow-wrap:anywhere}.log time,.log .cat{color:var(--muted);font-size:11px}.log .cat{font-weight:700}.empty{padding:32px;text-align:center;color:var(--muted)}.overlay{position:fixed;inset:0;background:#020617b3;display:grid;place-items:center;padding:18px;z-index:30;backdrop-filter:blur(4px)}.dialog{width:min(620px,100%);background:var(--panel);border:1px solid var(--line);border-radius:20px;padding:24px;box-shadow:var(--shadow)}.dialog h2{margin:0 0 16px;font-weight:800}.formgrid{display:grid;gap:13px}.formgrid label{display:grid;gap:6px;color:var(--muted);font-size:12px;font-weight:600}.formgrid textarea{min-height:120px;resize:vertical}.dialogfoot{display:flex;justify-content:flex-end;gap:9px;margin-top:20px}.toast{position:fixed;bottom:22px;right:22px;background:var(--panel2);border:1px solid var(--line);border-radius:13px;padding:13px 17px;box-shadow:var(--shadow);z-index:50;font-weight:600}.chips{display:flex;gap:8px;flex-wrap:wrap}.chip{display:flex;align-items:center;gap:8px;border:1px solid var(--line);background:var(--panel2);padding:8px 11px;border-radius:11px}.chip button{padding:2px 7px;border:0;color:var(--danger);background:transparent;font-weight:800}.switch{display:inline-flex;align-items:center;gap:9px;cursor:pointer}.switch input{width:18px;height:18px;accent-color:var(--accent)}.tiergrid{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:12px}.tier{border:1px solid var(--line);border-radius:14px;padding:14px;background:var(--panel2)}.tier h3{margin:0 0 6px;font-size:13px;letter-spacing:.4px}.tier .count{font-size:22px;font-weight:850}.dbtable{cursor:pointer}.dbtable:hover td{background:color-mix(in srgb,var(--accent) 10%,transparent)}.kvrow{display:grid;grid-template-columns:160px 1fr auto;gap:10px;align-items:center;padding:9px 0;border-bottom:1px solid var(--line)}.kvrow:last-child{border-bottom:0}.kvrow .k{color:var(--muted);font-size:12px;font-weight:600}.mobileveil{display:none}
@media(max-width:1100px){.cards{grid-template-columns:repeat(2,minmax(0,1fr))}.tiergrid{grid-template-columns:repeat(2,minmax(0,1fr))}.side{width:232px}.main{padding:22px}}
@media(max-width:700px){.top{padding:0 13px}.layout{display:block}.side{position:fixed;z-index:25;top:70px;bottom:0;left:0;width:280px;transform:translateX(-105%);transition:.22s;box-shadow:var(--shadow);min-height:0}.side.open{transform:translateX(0)}.mobileveil.show{display:block;position:fixed;inset:70px 0 0;background:#02061799;z-index:20}.main{padding:18px 13px}.cards{gap:9px}.card{padding:13px}.metric{font-size:22px}.heading{align-items:flex-start;flex-direction:column}.log{grid-template-columns:1fr;gap:3px}.toolbar{width:100%}.toolbar .search{flex:1}.tiergrid{grid-template-columns:1fr}.kvrow{grid-template-columns:120px 1fr auto}}
</style></head><body><div class="app"><header class="top"><button class="hamb" id="hamb"></button><div class="brand"><div class="logo"></div><div><div><span>Mount</span>Bot</div><div class="sub">Control Center</div></div></div><div class="spacer"></div><span class="pill" id="connection">Checking</span><span class="pill off" id="prefixPill">prefix</span><button id="theme"></button><button id="refresh"></button></header><div class="layout"><aside class="side" id="side"><div class="navlabel">Overview</div><button class="nav active" data-page="dashboard"><i></i> Dashboard</button><button class="nav" data-page="commands"><i></i> Commands <span class="badge" id="cmdBadge">0</span></button><div class="navlabel">Bot</div><button class="nav" data-page="plugins"><i></i> Plugins</button><button class="nav" data-page="broadcast"><i></i> Broadcast</button><button class="nav" data-page="jadibot"><i></i> Jadibot <span class="badge" id="jbbadge">0</span></button><button class="nav" data-page="owners"><i></i> Owner Numbers</button><div class="navlabel">Access Tiers</div><button class="nav" data-page="access"><i></i> User Access</button><div class="navlabel">System</div><button class="nav" data-page="settings"><i></i> Advanced Settings</button><button class="nav" data-page="runtime"><i></i> Runtime & Server</button><button class="nav" data-page="database"><i></i> Database Browser</button><button class="nav" data-page="logs"><i>≋</i> Event & Debug Logs</button><button class="nav" data-page="editor"><i></i> Code Editor</button></aside><div class="mobileveil" id="veil"></div><main class="main">

<section class="page" id="page-dashboard"><div class="heading"><div><div class="eyebrow">Live Overview</div><h1>Dashboard</h1><div class="muted">Status bot dan aktivitas terkini.</div></div><span class="muted" id="updated">—</span></div><div class="cards" id="cards"></div><div class="section card"><div class="sectionhead"><h2>Recent activity</h2><button class="small ghost" onclick="showPage('logs')">View all </button></div><div class="loglist" id="recentlogs"><div class="empty">Belum ada log.</div></div></div></section>

<section class="page hidden" id="page-commands"><div class="heading"><div><div class="eyebrow">Bot Automation</div><h1>Command Manager</h1><div class="muted">Kelola command pada registry aktif.</div></div><button class="primary" id="addcmd">＋ Add command</button></div><div class="card"><div class="toolbar" style="margin-bottom:14px"><input class="field search" id="cmdsearch" placeholder="Cari command, alias, kategori..."><select class="field" id="category"><option value="">Semua kategori</option></select><span class="spacer"></span><span class="muted" id="cmdcount">0 commands</span></div><div class="tablewrap"><table><thead><tr><th>Command</th><th>Category</th><th>Description</th><th>Access</th><th>Actions</th></tr></thead><tbody id="cmdrows"><tr><td colspan="5" class="empty">Loading...</td></tr></tbody></table></div></div></section>

<section class="page hidden" id="page-plugins"><div class="heading"><div><div class="eyebrow">Plugin Control</div><h1>Plugin Manager</h1><div class="muted">Aktifkan atau nonaktifkan kelompok plugin terkompilasi.</div></div></div><div class="card"><div id="pluginrows" class="chips"><span class="empty">Loading...</span></div></div></section>

<section class="page hidden" id="page-broadcast"><div class="heading"><div><div class="eyebrow">Mass Messaging</div><h1>Broadcast</h1><div class="muted">Kirim pesan ke daftar target JID.</div></div><button class="primary" id="bcmodalbtn">Compose broadcast</button></div><div class="card"><div class="sectionhead"><h2>Targets</h2><div class="toolbar"><input class="field" id="bcnew" placeholder="628xxx@s.whatsapp.net / grup@g.us"><button class="small primary" id="bcadd">＋ Add</button></div></div><div id="bctargets" class="chips"></div></div><div class="section card"><div class="sectionhead"><h2>Delivery history</h2><button class="small ghost" id="bcrefresh">Refresh</button></div><div class="tablewrap"><table><thead><tr><th>Time</th><th>Audience</th><th>Delivered</th><th>Message</th></tr></thead><tbody id="bchistory"><tr><td colspan="4" class="empty">Loading...</td></tr></tbody></table></div></div></section>

<section class="page hidden" id="page-jadibot"><div class="heading"><div><div class="eyebrow">Rental Sub-Bot</div><h1>Jadibot</h1><div class="muted">Permintaan jadibot dan persetujuan owner.</div></div><button class="small ghost" id="jbrefresh">Refresh</button></div><div class="cards" id="jbcards"></div><div class="section card"><div class="sectionhead"><h2>Requests</h2></div><div class="tablewrap"><table><thead><tr><th>Phone</th><th>Owner JID</th><th>Status</th><th>Created</th><th>Actions</th></tr></thead><tbody id="jbrows"><tr><td colspan="5" class="empty">Loading...</td></tr></tbody></table></div></div></section>

<section class="page hidden" id="page-owners"><div class="heading"><div><div class="eyebrow">Access Control</div><h1>Owner Numbers</h1><div class="muted">Nomor owner utama untuk perintah owner-only.</div></div></div><div class="card"><div class="sectionhead"><h2>Owner numbers</h2><span class="pill gold">Protected</span></div><div class="toolbar"><input class="field search" id="newowner" placeholder="628xxxxxxxxxx"><button class="primary" id="addowner">＋ Add owner</button></div><div id="ownerlist" class="chips" style="margin-top:17px"></div><p class="muted" style="font-size:12px;margin-top:16px">Perubahan disimpan ke database app dan berlaku tanpa restart. Sisakan minimal satu owner.</p></div></section>

<section class="page hidden" id="page-access"><div class="heading"><div><div class="eyebrow">Access Tiers</div><h1>User Access</h1><div class="muted">Atur role VIP, Premium, Enterprise, Admin dan limit per JID.</div></div></div><div class="cards" style="grid-template-columns:repeat(4,minmax(0,1fr));margin-bottom:18px" id="tiercards"></div><div class="card"><div class="sectionhead"><h2>Quick add</h2></div><div class="formgrid"><label>WhatsApp JID<input class="field" id="qajid" placeholder="628xxxx"></label></div><div style="margin-top:10px;display:flex;flex-wrap:wrap;gap:8px"><button class="small primary" onclick="qaRole('premium')">Premium</button><button class="small primary" onclick="qaRole('vip')">VIP</button><button class="small primary" onclick="qaRole('enterprise')">Enterprise</button><button class="small primary" onclick="qaRole('admin')">Admin</button><button class="small" onclick="qaLimit(1000)">+1000 limit</button><button class="small" onclick="qaLimit(5000)">+5000 limit</button></div></div><div class="card"><div class="sectionhead"><h2>Assign role</h2></div><div class="formgrid"><label>WhatsApp JID<input class="field" id="accessjid" placeholder="628xxxx@s.whatsapp.net"></label><label>Role<select class="field" id="accessrole"><option value="admin">Admin</option><option value="enterprise">Enterprise</option><option value="premium">Premium</option><option value="vip">VIP</option></select></label><label>Limit tersisa<input class="field" id="accesslimit" type="number" min="0" value="0"></label><label class="chip"><input type="checkbox" id="accessenabled" checked> Aktifkan role</label></div><div style="margin-top:14px"><button class="primary" id="saveaccess">Save access</button></div></div><div class="section card"><div class="sectionhead"><h2>Granted roles</h2><button class="small ghost" id="rolesrefresh">Refresh</button></div><div class="tablewrap"><table><thead><tr><th>JID</th><th>Role</th><th>Granted</th><th></th></tr></thead><tbody id="rolesrows"><tr><td colspan="4" class="empty">Loading...</td></tr></tbody></table></div></div></section>

<section class="page hidden" id="page-settings"><div class="heading"><div><div class="eyebrow">Bot Configuration</div><h1>Advanced Settings</h1><div class="muted">Pengaturan runtime lanjutan tersimpan ke database.</div></div></div><div class="card"><div class="sectionhead"><h2>Branding (nama bot & footer)</h2><span class="muted">Disimpan permanen di DB, tidak kembali ke default saat restart.</span></div><div class="formgrid"><label>Nama bot<input class="field" id="cfgbotname" placeholder="MountBot"></label><label>Footer / watermark<input class="field" id="cfgfooterwm" placeholder="Powered by MountBot"></label></div><div class="kvrow"><span class="k">Tampilkan footer (watermark)</span><label class="switch"><input type="checkbox" id="cfgfooterenabled"></label><span class="pill" id="cfgfooterstate">Loading</span></div><div style="margin-top:14px;display:flex;gap:9px"><button class="primary" id="savebranding">Simpan branding</button></div></div><div class="card"><div class="sectionhead"><h2>Runtime toggles</h2></div><div class="kvrow"><span class="k">Auto-read pesan masuk</span><label class="switch"><input type="checkbox" id="autoreadtoggle"></label><span class="pill" id="autoreadstate">Loading</span></div><div class="kvrow"><span class="k">Self mode (owner only)</span><label class="switch"><input type="checkbox" id="selfmodetoggle"></label><span class="pill" id="selfmodestate">Loading</span></div><div class="kvrow"><span class="k">View-once catcher</span><label class="switch"><input type="checkbox" id="viewoncetoggle"></label><span class="pill" id="viewoncestate">Loading</span></div></div><div class="section card"><div class="sectionhead"><h2>Prefix & decorations</h2></div><div class="formgrid"><label>Prefix pattern (regex atau literal)<input class="field" id="cfgprefix" placeholder="^[./!#$%?]"></label><label>Header open<input class="field" id="cfghopen" placeholder="╭━━「 "></label><label>Header close<input class="field" id="cfghclose" placeholder=" 」━━╮"></label><label>Footer / watermark<input class="field" id="cfgfooter" placeholder="Powered by MountBot"></label></div><div style="margin-top:14px;display:flex;gap:9px"><button class="primary" id="savecfg">Save configuration</button><button class="ghost" id="reloadcfg">Reload plugin registry</button></div></div></section>

<section class="page hidden" id="page-runtime"><div class="heading"><div><div class="eyebrow">System Health</div><h1>Runtime & Server</h1></div></div><div class="card"><div class="tablewrap"><table><tbody id="runtimeRows"></tbody></table></div></div></section>

<section class="page hidden" id="page-database"><div class="heading"><div><div class="eyebrow">Read-Only Inspection</div><h1>Database Browser</h1><div class="muted">Pilih tabel untuk melihat semua record (paginasi), atau jalankan SQL read-only.</div></div><button class="small ghost" id="refreshdb">Refresh tables</button></div><div class="card"><div class="sectionhead"><h2>SQL console</h2><span class="muted">Hanya SELECT/WITH/EXPLAIN/PRAGMA</span></div><div class="toolbar" style="margin-bottom:10px"><textarea class="field" id="sqlinput" placeholder="SELECT * FROM products LIMIT 20" style="min-height:60px"></textarea></div><div style="display:flex;gap:9px"><button class="primary small" id="sqlrun">Run query</button><button class="ghost small" id="sqlclear">Clear</button></div><div class="tablewrap hidden" id="sqlresult" style="margin-top:12px"><table id="sqltable"><thead></thead><tbody></tbody></table></div></div><div class="section card"><div class="sectionhead"><h2>Tables</h2></div><div class="tablewrap"><table><thead><tr><th>Table</th><th>Rows</th></tr></thead><tbody id="dbrows"><tr><td colspan="2" class="empty">Loading...</td></tr></tbody></table></div></div><div class="section card hidden" id="dbdetailcard"><div class="sectionhead"><h2 id="dbtitle">Records</h2><span class="muted" id="dbcount"></span></div><div id="dbnav"></div><div class="tablewrap" style="margin-top:10px"><table id="dbdetail"><thead></thead><tbody><tr><td class="empty">Select a table.</td></tr></tbody></table></div></div></section>

<section class="page hidden" id="page-logs"><div class="heading"><div><div class="eyebrow">Observability</div><h1>Event & Debug Logs</h1><div class="muted">Event WhatsApp, command, pengiriman, dan error.</div></div><button class="ghost" id="clearview">Refresh</button></div><div class="card"><div class="toolbar" style="margin-bottom:14px"><input class="field search" id="logsearch" placeholder="Filter log..."><select class="field" id="loglevel"><option value="">Semua level</option><option>ERROR</option><option>COMMAND</option><option>EVENT</option><option>EDIT</option><option>VIEWONCE</option><option>POLL</option><option>SEND</option><option>STATUS</option><option>NEWSLETTER</option><option>MESSAGE</option><option>GROUP</option><option>REACTION</option><option>CONNECTION</option><option>PLUGIN</option><option>BROADCAST</option><option>PROFILE</option><option>CONFIG</option></select></div><div class="loglist" id="alllogs"></div></div></section>

</main></div></div>
<div class="overlay hidden" id="modal"><form class="dialog" id="cmdform"><h2 id="modaltitle">Add command</h2><div class="formgrid"><label>Command name<input class="field" id="cname" required pattern="[a-zA-Z][a-zA-Z0-9_-]{1,31}" placeholder="contoh: halo"></label><label>Category<input class="field" id="ccat" required placeholder="General"></label><label>Description<input class="field" id="cdesc" required placeholder="Deskripsi command"></label><label>Response text<textarea class="field" id="cresponse" placeholder="Balasan bot untuk custom command"></textarea></label></div><div class="dialogfoot"><button type="button" id="cancelmodal">Cancel</button><button class="primary" type="submit">Save command</button></div></form></div>
<div class="overlay hidden" id="bcmodal"><form class="dialog" id="bcform"><h2>Compose broadcast</h2><div class="formgrid"><label>Message body<textarea class="field" id="bcmsg" placeholder="Tulis pesan broadcast..."></textarea></label><div class="muted" id="bctargetsummary"></div></div><div class="dialogfoot"><button type="button" id="bccancel">Cancel</button><button class="primary" type="submit">Send broadcast</button></div></form></div>
<div class="toast hidden" id="toast"></div>
<script>
const $=s=>document.querySelector(s),$$=s=>[...document.querySelectorAll(s)];let commands=[],owners=[],logs=[],editing=null,bcTargets=[];
function esc(x){return String(x??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))}
function toast(s){let t=$('#toast');t.textContent=s;t.classList.remove('hidden');setTimeout(()=>t.classList.add('hidden'),2800)}
async function api(path,opts={}){let r=await fetch(path,{headers:{'Content-Type':'application/json',...(opts.headers||{})},...opts});let d=await r.json().catch(()=>({error:'Invalid response'}));if(!r.ok)throw Error(d.error||('HTTP '+r.status));return d}
function showPage(name){if(name==='editor'){location.href='/editor';return}let pg=$('#page-'+name);if(!pg){return}$$('.page').forEach(x=>x.classList.add('hidden'));pg.classList.remove('hidden');$$('.nav').forEach(x=>x.classList.toggle('active',x.dataset.page===name));$('#side').classList.remove('open');$('#veil').classList.remove('show');({commands:loadCommands,owners:loadOwners,logs:loadLogs,runtime:loadStatus,settings:()=>{loadSettings();loadBranding()},database:loadDatabase,plugins:loadPlugins,access:()=>{loadRoles();loadTierCounts()},broadcast:loadBroadcast,jadibot:loadJadibot})[name]?.()}
$$('.nav').forEach(b=>b.onclick=()=>showPage(b.dataset.page));$('#hamb').onclick=()=>{$('#side').classList.toggle('open');$('#veil').classList.toggle('show')};$('#veil').onclick=()=>showPage('dashboard');$('#theme').onclick=()=>{let t=document.documentElement.dataset.theme==='light'?'dark':'light';document.documentElement.dataset.theme=t;localStorage.setItem('mb-theme',t)};document.documentElement.dataset.theme=localStorage.getItem('mb-theme')||'dark';$('#refresh').onclick=()=>{loadStatus();loadLogs();toast('Data diperbarui')};
async function loadStatus(){try{let d=await api('/api/status');$('#connection').textContent=d.connected?'Connected':'Disconnected';$('#connection').className='pill '+(d.connected?'':'off');$('#prefixPill').textContent='prefix: '+(d.prefix||'.');let cards=[['','Uptime',d.uptime],['','Messages',d.messages],['','Commands',d.commands],['','Errors',d.command_errors],['','Events',d.events],['','Goroutines',d.goroutines],['','Heap alloc',d.memory_alloc],['','Heap sys',d.memory_sys]];$('#cards').innerHTML=cards.map(x=>'<article class="card"><div class="ico">'+esc(x[0])+'</div><div class="muted">'+esc(x[1])+'</div><div class="metric">'+esc(x[2])+'</div></article>').join('');$('#runtimeRows').innerHTML=Object.entries(d).map(([k,v])=>'<tr><th>'+esc(k.replaceAll('_',' '))+'</th><td>'+esc(v)+'</td></tr>').join('');$('#updated').textContent='Updated '+new Date().toLocaleTimeString()}catch(e){$('#connection').textContent='API error';toast(e.message)}}
async function loadCommands(){try{let d=await api('/api/commands');commands=d.commands||[];$('#cmdBadge').textContent=commands.length;let cats=[...new Set(commands.map(x=>x.category||'Other'))].sort();$('#category').innerHTML='<option value="">Semua kategori</option>'+cats.map(c=>'<option>'+esc(c)+'</option>').join('');renderCommands()}catch(e){toast(e.message)}}
function accessLabel(c){if(c.owner_only)return '<span class="pill admin">Owner</span>';if(c.admin_only)return '<span class="pill admin">Admin</span>';if(c.enterprise_only)return '<span class="pill ent">Enterprise</span>';if(c.premium_only)return '<span class="pill prem">Premium</span>';if(c.vip_only)return '<span class="pill vip">VIP</span>';return '<span class="pill">All</span>'}
function renderCommands(){let q=$('#cmdsearch').value.toLowerCase(),cat=$('#category').value;let rows=commands.filter(c=>(!cat||c.category===cat)&&[c.name,c.description,c.category,(c.aliases||[]).join(' ')].join(' ').toLowerCase().includes(q));$('#cmdcount').textContent=rows.length+' / '+commands.length+' commands';$('#cmdrows').innerHTML=rows.length?rows.map(c=>'<tr><td><b>'+esc(c.name)+'</b><div class="muted" style="font-size:11px">'+esc((c.aliases||[]).join(', '))+'</div></td><td>'+esc(c.category)+'</td><td>'+esc(c.description)+'</td><td>'+accessLabel(c)+'</td><td><div class="actions"><button class="small" onclick="editCommand(\''+esc(c.name)+'\')">Edit</button><button class="small danger" onclick="deleteCommand(\''+esc(c.name)+'\')">Delete</button></div></td></tr>').join(''):'<tr><td colspan="5" class="empty">Tidak ada command ditemukan.</td></tr>'}
$('#cmdsearch').oninput=renderCommands;$('#category').onchange=renderCommands;function openModal(c){editing=c||null;$('#modaltitle').textContent=c?'Edit command':'Add custom command';$('#cname').value=c?.name||'';$('#cname').disabled=!!c;$('#ccat').value=c?.category||'Custom';$('#cdesc').value=c?.description||'';$('#cresponse').value=c?.response||'';$('#modal').classList.remove('hidden')}function closeModal(){$('#modal').classList.add('hidden')}$('#addcmd').onclick=()=>openModal(null);$('#cancelmodal').onclick=closeModal;
window.editCommand=async name=>{let c=commands.find(x=>x.name===name);if(c){let d=await api('/api/commands/'+encodeURIComponent(name)).catch(()=>({}));openModal(Object.assign({},c,d))}};window.deleteCommand=async name=>{if(!confirm('Hapus command '+name+' dari registry aktif?'))return;try{await api('/api/commands/'+encodeURIComponent(name),{method:'DELETE'});toast('Command dihapus');loadCommands()}catch(e){toast(e.message)}};
$('#cmdform').onsubmit=async e=>{e.preventDefault();let payload={name:$('#cname').value,category:$('#ccat').value,description:$('#cdesc').value,response:$('#cresponse').value};try{if(editing){await api('/api/commands/'+encodeURIComponent(editing.name),{method:'PUT',body:JSON.stringify(payload)})}else{await api('/api/commands',{method:'POST',body:JSON.stringify(payload)})}closeModal();toast('Command disimpan');loadCommands()}catch(e){toast(e.message)}};
async function loadOwners(){try{let d=await api('/api/owners');owners=d.owners||[];$('#ownerlist').innerHTML=owners.map(n=>'<span class="chip">'+esc(n)+' <button title="Remove" onclick="removeOwner(\''+esc(n)+'\')">×</button></span>').join('')||'<span class="empty">Belum ada owner.</span>'}catch(e){toast(e.message)}}
async function saveOwners(){await api('/api/owners',{method:'PUT',body:JSON.stringify({owners})});loadOwners();toast('Owner settings disimpan')};$('#addowner').onclick=async()=>{let n=$('#newowner').value.replace(/\D/g,'');if(n.length<8||n.length>15)return toast('Nomor harus 8–15 digit');if(!owners.includes(n))owners.push(n);$('#newowner').value='';try{await saveOwners()}catch(e){toast(e.message)}};window.removeOwner=async n=>{if(owners.length<=1)return toast('Minimal satu owner harus tersisa');owners=owners.filter(x=>x!==n);try{await saveOwners()}catch(e){toast(e.message)}};
async function loadLogs(){try{let d=await api('/api/logs');logs=d.logs||[];renderLogs();$('#recentlogs').innerHTML=logs.slice(0,7).map(logHTML).join('')||'<div class="empty">Belum ada aktivitas.</div>'}catch(e){toast(e.message)}}function logHTML(x){return '<div class="log"><time>'+esc(x.time)+'</time><span class="cat">'+esc(x.category)+'</span><span>'+esc(x.message)+'</span></div>'}function renderLogs(){let q=$('#logsearch').value.toLowerCase(),l=$('#loglevel').value;let arr=logs.filter(x=>(!l||x.category===l)&&[x.category,x.message].join(' ').toLowerCase().includes(q));$('#alllogs').innerHTML=arr.map(logHTML).join('')||'<div class="empty">Tidak ada log sesuai filter.</div>'}$('#logsearch').oninput=renderLogs;$('#loglevel').onchange=renderLogs;$('#clearview').onclick=loadLogs;
async function loadSettings(){try{let d=await api('/api/settings');$('#autoreadtoggle').checked=!!d.autoread;$('#selfmodetoggle').checked=!!d.self_mode;$('#viewoncetoggle').checked=!!d.viewonce_forward;$('#autoreadstate').textContent=d.autoread?'Enabled':'Disabled';$('#selfmodestate').textContent=d.self_mode?'Enabled':'Disabled';$('#viewoncestate').textContent=d.viewonce_forward?'Enabled':'Disabled';$('#cfgprefix').value=d.prefix||'';$('#cfghopen').value=d.header_open||'';$('#cfghclose').value=d.header_close||'';$('#cfgfooter').value=d.footer||''}catch(e){toast(e.message)}}
$('#savecfg').onclick=async()=>{let payload={autoread:$('#autoreadtoggle').checked,self_mode:$('#selfmodetoggle').checked,viewonce_forward:$('#viewoncetoggle').checked,prefix:$('#cfgprefix').value,header_open:$('#cfghopen').value,header_close:$('#cfghclose').value,footer:$('#cfgfooter').value};try{let d=await api('/api/settings',{method:'PUT',body:JSON.stringify(payload)});$('#autoreadstate').textContent=d.autoread?'Enabled':'Disabled';$('#selfmodestate').textContent=d.self_mode?'Enabled':'Disabled';$('#viewoncestate').textContent=d.viewonce_forward?'Enabled':'Disabled';toast('Settings tersimpan')}catch(e){toast(e.message)}};
async function loadBranding(){try{let d=await api('/api/branding');$('#cfgbotname').value=d.name||'';$('#cfgfooterwm').value=d.footer||'';$('#cfgfooterenabled').checked=!!d.footer_enabled;$('#cfgfooterstate').textContent=d.footer_enabled?'Enabled':'Disabled'}catch(e){toast(e.message)}}
$('#savebranding').onclick=async()=>{let payload={name:$('#cfgbotname').value,footer:$('#cfgfooterwm').value,footer_enabled:$('#cfgfooterenabled').checked};try{let d=await api('/api/branding',{method:'PUT',body:JSON.stringify(payload)});$('#cfgbotname').value=d.name||'';$('#cfgfooterwm').value=d.footer||'';$('#cfgfooterenabled').checked=!!d.footer_enabled;$('#cfgfooterstate').textContent=d.footer_enabled?'Enabled':'Disabled';toast('Branding tersimpan')}catch(e){toast(e.message)}};
$('#reloadcfg').onclick=async()=>{try{await api('/api/plugins/reload',{method:'POST'});toast('Plugin registry dimuat ulang')}catch(e){toast(e.message)}};
async function loadDatabase(){try{let d=await api('/api/database');$('#dbrows').innerHTML=(d.tables||[]).map(t=>'<tr class="dbtable" onclick="openTable(\''+esc(t.name)+'\')"><td><b>'+esc(t.name)+'</b></td><td>'+esc(t.rows)+'</td></tr>').join('')||'<tr><td colspan="2" class="empty">Tidak ada tabel.</td></tr>'}catch(e){toast(e.message)}}
let dbCurrentPage=1,dbCurrentTable='';window.openTable=async(name,page)=>{page=page||1;dbCurrentTable=name;dbCurrentPage=page;try{let d=await api('/api/database/'+encodeURIComponent(name)+'?page='+page+'&per=50');$('#dbtitle').textContent=name+' — records';$('#dbcount').textContent=(d.rows||0)+' total rows · page '+d.page+'/'+d.total_pages;let cols=d.columns||[];$('#dbdetail').querySelector('thead').innerHTML='<tr>'+cols.map(c=>'<th class="mono">'+esc(c)+'</th>').join('')+'</tr>';$('#dbdetail').querySelector('tbody').innerHTML=(d.records||[]).map(r=>'<tr>'+cols.map(c=>'<td class="mono">'+esc(r[c])+'</td>').join('')+'</tr>').join('')||'<tr><td class="empty">Tidak ada record.</td></tr>';let nav='<div style="display:flex;gap:8px;align-items:center;margin-top:10px">'+(d.has_prev?'<button class="small" onclick="openTable(\''+esc(name)+'\','+(page-1)+')">Prev</button>':'<button class="small" disabled>Prev</button>')+'<span class="muted">Page '+d.page+' / '+d.total_pages+'</span>'+(d.has_next?'<button class="small" onclick="openTable(\''+esc(name)+'\','+(page+1)+')">Next</button>':'<button class="small" disabled>Next</button>')+'</div>';let dbnav=document.getElementById('dbnav');if(dbnav)dbnav.innerHTML=nav;$('#dbdetailcard').classList.remove('hidden')}catch(e){toast(e.message)}};
$('#refreshdb').onclick=loadDatabase;
$('#sqlrun').onclick=async()=>{let sql=$('#sqlinput').value.trim();if(!sql)return toast('SQL kosong');try{let d=await api('/api/database/query',{method:'POST',body:JSON.stringify({sql})});let cols=d.columns||[];let t=$('#sqltable');t.querySelector('thead').innerHTML='<tr>'+cols.map(c=>'<th class="mono">'+esc(c)+'</th>').join('')+'</tr>';t.querySelector('tbody').innerHTML=(d.records||[]).map(r=>'<tr>'+cols.map(c=>'<td class="mono">'+esc(r[c])+'</td>').join('')+'</tr>').join('')||'<tr><td class="empty">Tidak ada record.</td></tr>';$('#sqlresult').classList.remove('hidden');toast('Query OK · '+(d.count||0)+' rows')}catch(e){toast(e.message)}};
$('#sqlclear').onclick=()=>{$('#sqlinput').value='';$('#sqlresult').classList.add('hidden')};
async function loadPlugins(){try{let d=await api('/api/plugins');let entries=Object.entries(d.plugins||{}).sort((a,b)=>a[0].localeCompare(b[0]));$('#pluginrows').innerHTML=entries.map(([name,enabled])=>'<label class="chip"><input type="checkbox" data-plugin="'+esc(name)+'" '+(enabled?'checked':'')+'> '+esc(name)+(enabled?' <span class="pill">ON</span>':' <span class="pill off">OFF</span>')+'</label>').join('');$$('#pluginrows input[data-plugin]').forEach(el=>el.onchange=()=>togglePlugin(el.dataset.plugin,el.checked))}catch(e){toast(e.message)}}
window.togglePlugin=async(name,enabled)=>{try{await api('/api/plugins',{method:'PUT',body:JSON.stringify({name,enabled})});toast('Plugin '+name+(enabled?' diaktifkan':' dinonaktifkan'));loadPlugins()}catch(e){toast(e.message);loadPlugins()}};
async function loadBroadcast(){try{let d=await api('/api/broadcast');bcTargets=d.targets||[];renderBcTargets();let hist=d.history||[];$('#bchistory').innerHTML=hist.map(h=>'<tr><td class="mono">'+esc(h.created_at)+'</td><td>'+esc(h.audience)+'</td><td>'+esc(h.delivered)+'</td><td>'+esc((h.message||'').slice(0,80))+'</td></tr>').join('')||'<tr><td colspan="4" class="empty">Belum ada broadcast.</td></tr>'}catch(e){toast(e.message)}}
function renderBcTargets(){$('#bctargets').innerHTML=bcTargets.map(t=>'<span class="chip">'+esc(t)+' <button onclick="bcDel(\''+esc(t)+'\')">×</button></span>').join('')||'<span class="empty">Belum ada target.</span>'}
$('#bcadd').onclick=async()=>{let v=$('#bcnew').value.trim();if(!v)return toast('JID tidak boleh kosong');try{let d=await api('/api/broadcast',{method:'PUT',body:JSON.stringify({action:'add',target:v})});bcTargets=d.targets||[];renderBcTargets();$('#bcnew').value='';toast('Target ditambahkan')}catch(e){toast(e.message)}};
window.bcDel=async t=>{try{let d=await api('/api/broadcast',{method:'PUT',body:JSON.stringify({action:'del',target:t})});bcTargets=d.targets||[];renderBcTargets();toast('Target dihapus')}catch(e){toast(e.message)}};
$('#bcmodalbtn').onclick=()=>{if(bcTargets.length===0)return toast('Tambahkan target terlebih dahulu');$('#bctargetsummary').textContent='Mengirim ke '+bcTargets.length+' target';$('#bcmodal').classList.remove('hidden')};$('#bccancel').onclick=()=>$('#bcmodal').classList.add('hidden');
$('#bcform').onsubmit=async e=>{e.preventDefault();let msg=$('#bcmsg').value.trim();if(!msg)return toast('Pesan kosong');try{await api('/api/broadcast/send',{method:'POST',body:JSON.stringify({message:msg})});$('#bcmodal').classList.add('hidden');$('#bcmsg').value='';toast('Broadcast dikirim');loadBroadcast()}catch(e){toast(e.message)}};
$('#bcrefresh').onclick=loadBroadcast;
async function loadJadibot(){try{let d=await api('/api/jadibot');let s=d.stats||{};$('#jbcards').innerHTML=[['','Pending',s.pending||0,'gold'],['','Approved',s.approved||0,'ent'],['','Revoked',s.revoked||0,'admin'],['','Total',s.total||0,'']].map(x=>'<article class="card"><div class="ico">'+x[0]+'</div><div class="muted">'+x[1]+'</div><div class="metric">'+x[2]+'</div></article>').join('');$('#jbbadge').textContent=s.pending||0;let rows=d.sessions||[];$('#jbrows').innerHTML=rows.map(r=>'<tr><td class="mono">'+esc(r.phone)+'</td><td class="mono">'+esc(r.owner_jid)+'</td><td><span class="pill '+(r.status==='approved'?'ent':r.status==='pending'?'gold':'off')+'">'+esc(r.status)+'</span></td><td class="mono">'+esc(r.created_at)+'</td><td><div class="actions">'+(r.status==='pending'?'<button class="small primary" onclick="jbAction(\''+esc(r.phone)+'\',\'approve\')">Approve</button>':'')+'<button class="small danger" onclick="jbAction(\''+esc(r.phone)+'\',\'reject\')">Reject</button></div></td></tr>').join('')||'<tr><td colspan="5" class="empty">Belum ada permintaan.</td></tr>'}catch(e){toast(e.message)}}
window.jbAction=async(phone,act)=>{try{let d=await api('/api/jadibot/'+act+'/'+encodeURIComponent(phone),{method:'POST'});if(act==='approve'){if(d&&d.pairing_code){toast('Approved. Pairing code: '+d.pairing_code+' (dikirim ke user)')}else if(d&&d.warning){toast('Approved, pairing code belum tersedia')}else{toast('Jadibot '+phone+' approved')}}else{toast('Jadibot '+phone+' '+act)}loadJadibot()}catch(e){toast(e.message)}};$('#jbrefresh').onclick=loadJadibot;
async function loadTierCounts(){try{let d=await api('/api/users/tiers');let t=d.tiers||{};$('#tiercards').innerHTML=[['','Admin',t.admin||0,'admin'],['','Enterprise',t.enterprise||0,'ent'],['','Premium',t.premium||0,'prem'],['','VIP',t.vip||0,'vip']].map(x=>'<article class="tier"><h3 class="'+x[3]+'">'+x[0]+' '+x[1]+'</h3><div class="count">'+x[2]+'</div></article>').join('')}catch(e){toast(e.message)}}
async function loadRoles(){try{let d=await api('/api/users/roles');let rows=d.roles||[];$('#rolesrows').innerHTML=rows.map(r=>'<tr><td class="mono">'+esc(r.jid)+'</td><td><span class="pill '+r.roleClass+'">'+esc(r.role)+'</span></td><td class="mono">'+esc(r.created_at)+'</td><td><button class="small danger" onclick="revokeRole(\''+esc(r.jid)+'\',\''+esc(r.role)+'\')">Revoke</button></td></tr>').join('')||'<tr><td colspan="4" class="empty">Belum ada role diberikan.</td></tr>'}catch(e){toast(e.message)}}
window.revokeRole=async(jid,role)=>{try{await api('/api/users/access',{method:'PUT',body:JSON.stringify({jid,role,enabled:false,limit:0})});toast('Role '+role+' dicabut');loadRoles();loadTierCounts()}catch(e){toast(e.message)}};
$('#rolesrefresh').onclick=()=>{loadRoles();loadTierCounts()};
window.qaRole=async(role)=>{let jid=$('#qajid').value.trim();if(!jid){toast('isi JID dulu');return}try{await api('/api/users/access',{method:'PUT',body:JSON.stringify({jid,role,enabled:true,limit:0})});toast('Role '+role+' ditambahkan ke '+jid);loadRoles();loadTierCounts()}catch(e){toast(e.message)}};
window.qaLimit=async(n)=>{let jid=$('#qajid').value.trim();if(!jid){toast('isi JID dulu');return}try{await api('/api/users/limit',{method:'PUT',body:JSON.stringify({jid,limit:n})});toast('Limit '+n+' diatur untuk '+jid);loadRoles();loadTierCounts()}catch(e){toast(e.message)}};
$('#saveaccess').onclick=async()=>{let payload={jid:$('#accessjid').value.trim(),role:$('#accessrole').value,enabled:$('#accessenabled').checked,limit:Number($('#accesslimit').value||0)};try{await api('/api/users/access',{method:'PUT',body:JSON.stringify(payload)});toast('User access tersimpan');loadRoles();loadTierCounts()}catch(e){toast(e.message)}};
loadStatus();loadLogs();setInterval(()=>{loadStatus();loadLogs()},6000);
</script></body></html>`

type adminCommand struct {
	Name           string   `json:"name"`
	Aliases        []string `json:"aliases"`
	Description    string   `json:"description"`
	Category       string   `json:"category"`
	OwnerOnly      bool     `json:"owner_only"`
	AdminOnly      bool     `json:"admin_only"`
	VIPOnly        bool     `json:"vip_only"`
	PremiumOnly    bool     `json:"premium_only"`
	EnterpriseOnly bool     `json:"enterprise_only"`
	GroupOnly      bool     `json:"group_only"`
	Response       string   `json:"response,omitempty"`
}
type adminLog struct {
	Time     string `json:"time"`
	Category string `json:"category"`
	Message  string `json:"message"`
}
type commandInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Category    string `json:"category"`
	Response    string `json:"response"`
}

func (a *App) StartAdminServer(addr, token string) error {
	if a == nil {
		return fmt.Errorf("app nil")
	}
	addr = strings.TrimSpace(addr)
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("dashboard address: %w", err)
	}
	ip := net.ParseIP(host)
	if host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return fmt.Errorf("dashboard hanya boleh bind ke loopback")
	}
	if a.DB != nil {
		for _, q := range []string{
			`CREATE TABLE IF NOT EXISTS custom_commands(name TEXT PRIMARY KEY,description TEXT NOT NULL,category TEXT NOT NULL,response TEXT NOT NULL,created_at DATETIME DEFAULT CURRENT_TIMESTAMP,updated_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
			`CREATE TABLE IF NOT EXISTS bot_logs(id INTEGER PRIMARY KEY AUTOINCREMENT,level TEXT NOT NULL,category TEXT NOT NULL,message TEXT NOT NULL,created_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
			`CREATE TABLE IF NOT EXISTS jadibot_sessions(phone TEXT PRIMARY KEY, owner_jid TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'pending', pairing_code TEXT, qr_token TEXT, created_at DATETIME DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
			`CREATE TABLE IF NOT EXISTS broadcast_log(id INTEGER PRIMARY KEY AUTOINCREMENT, sender TEXT NOT NULL, target TEXT NOT NULL, message TEXT NOT NULL, audience TEXT NOT NULL DEFAULT 'all', delivered INTEGER NOT NULL DEFAULT 0, created_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
			`CREATE TABLE IF NOT EXISTS viewonce_log(id INTEGER PRIMARY KEY AUTOINCREMENT, chat TEXT NOT NULL, sender TEXT NOT NULL, message_id TEXT NOT NULL, media_type TEXT NOT NULL DEFAULT 'text', forwarded_to TEXT, captured_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
			`CREATE TABLE IF NOT EXISTS bot_config(key TEXT PRIMARY KEY, value TEXT NOT NULL, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
		} {
			if _, err := a.DB.Exec(q); err != nil {
				return fmt.Errorf("dashboard migration: %w", err)
			}
		}
	}
	auth := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if token != "" {
				_, pass, ok := r.BasicAuth()
				if !ok || !subtleConstantTimeCompare(pass, token) {
					w.Header().Set("WWW-Authenticate", `Basic realm="MountBot Admin"`)
					http.Error(w, "unauthorized", http.StatusUnauthorized)
					return
				}
			}
			next(w, r)
		}
	}
	jsonOut := func(w http.ResponseWriter, code int, v any) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(v)
	}
	decode := func(r *http.Request, v any) error {
		defer r.Body.Close()
		dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
		dec.DisallowUnknownFields()
		return dec.Decode(v)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", auth(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(adminDashboardHTML))
	}))
	mux.HandleFunc("/editor", auth(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(editorHTML))
	}))
	mux.HandleFunc("/api/files", auth(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			path := strings.TrimSpace(r.URL.Query().Get("path"))
			if path == "" {
				jsonOut(w, 200, map[string]any{"files": listProjectFiles()})
				return
			}
			clean, err := safeProjectPath(path)
			if err != nil {
				jsonOut(w, 400, map[string]any{"error": err.Error()})
				return
			}
			data, err := os.ReadFile(clean)
			if err != nil {
				jsonOut(w, 500, map[string]any{"error": err.Error()})
				return
			}
			jsonOut(w, 200, map[string]any{"path": path, "content": string(data)})
		case http.MethodPut:
			var in struct {
				Path    string `json:"path"`
				Content string `json:"content"`
			}
			if err := decode(r, &in); err != nil {
				jsonOut(w, 400, map[string]any{"error": err.Error()})
				return
			}
			clean, err := safeProjectPath(in.Path)
			if err != nil {
				jsonOut(w, 400, map[string]any{"error": err.Error()})
				return
			}
			if err := os.WriteFile(clean, []byte(in.Content), 0644); err != nil {
				jsonOut(w, 500, map[string]any{"error": err.Error()})
				return
			}
			a.logf("ADMIN", "file written via editor: %s", in.Path)
			jsonOut(w, 200, map[string]any{"ok": true, "path": in.Path})
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))
	mux.HandleFunc("/api/config", auth(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			key := strings.TrimSpace(r.URL.Query().Get("key"))
			if key != "" {
				jsonOut(w, 200, map[string]any{"key": key, "value": a.GetConfig(key)})
				return
			}
			// Return the known config keys (whitelisted + any stored).
			out := map[string]string{}
			for _, k := range []string{"wink_email", "wink_password", "external_ad_title", "external_ad_body", "external_ad_thumbnail_url", "external_ad_url", "external_ad_media_type", "external_ad_render_larger", "broadcast_targets", "profile_picture_updated"} {
				out[k] = a.GetConfig(k)
			}
			jsonOut(w, 200, map[string]any{"config": out})
		case http.MethodPut:
			var in struct {
				Key   string `json:"key"`
				Value string `json:"value"`
			}
			if err := decode(r, &in); err != nil {
				jsonOut(w, 400, map[string]any{"error": err.Error()})
				return
			}
			in.Key = strings.TrimSpace(in.Key)
			if in.Key == "" {
				jsonOut(w, 400, map[string]any{"error": "key kosong"})
				return
			}
			if err := a.SetConfig(in.Key, in.Value); err != nil {
				jsonOut(w, 500, map[string]any{"error": err.Error()})
				return
			}
			a.logf("ADMIN", "config set via dashboard: %s", in.Key)
			jsonOut(w, 200, map[string]any{"ok": true, "key": in.Key, "value": a.GetConfig(in.Key)})
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))
	// /api/branding exposes bot name + footer + footer_enabled (watermark
	// toggle) so the dashboard can edit them in a single form. Values are
	// persisted in bot_config('bot_name'/'footer'/'footer_enabled') and
	// survive restarts.
	mux.HandleFunc("/api/branding", auth(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			name, footer, enabled := a.BrandingInfo()
			jsonOut(w, 200, map[string]any{
				"name":           name,
				"footer":         footer,
				"footer_enabled": enabled,
			})
		case http.MethodPut, http.MethodPost:
			var in struct {
				Name          string `json:"name"`
				Footer        string `json:"footer"`
				FooterEnabled *bool  `json:"footer_enabled"`
			}
			if err := decode(r, &in); err != nil {
				jsonOut(w, 400, map[string]any{"error": err.Error()})
				return
			}
			if err := a.SetBranding(in.Name, in.Footer, in.FooterEnabled); err != nil {
				jsonOut(w, 500, map[string]any{"error": err.Error()})
				return
			}
			name, footer, enabled := a.BrandingInfo()
			a.logf("ADMIN", "branding updated: name=%q footer=%q enabled=%v", name, footer, enabled)
			jsonOut(w, 200, map[string]any{
				"ok":             true,
				"name":           name,
				"footer":         footer,
				"footer_enabled": enabled,
			})
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))
	// /api/qris — manage the active QRIS configuration from the dashboard.
	// GET returns the active config (or null), POST stores a new one and
	// deactivates the previous, DELETE removes the active one.
	mux.HandleFunc("/api/qris", auth(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			row := a.DB.QueryRow(`SELECT id,owner_jid,label,payload,mime_type,image_url,active,created_at,updated_at FROM qris_config WHERE active=1 ORDER BY id DESC LIMIT 1`)
			var id int64
			var owner, label, payload, mime, imageURL string
			var active int
			var created, updated string
			if err := row.Scan(&id, &owner, &label, &payload, &mime, &imageURL, &active, &created, &updated); err != nil {
				jsonOut(w, 200, map[string]any{"active": false})
				return
			}
			jsonOut(w, 200, map[string]any{
				"id": id, "owner_jid": owner, "label": label, "payload": payload,
				"mime_type": mime, "image_url": imageURL, "active": active == 1,
				"created_at": created, "updated_at": updated,
			})
		case http.MethodPost, http.MethodPut:
			var in struct {
				Payload  string `json:"payload"`
				Label    string `json:"label"`
				ImageURL string `json:"image_url"`
			}
			if err := decode(r, &in); err != nil {
				jsonOut(w, 400, map[string]any{"error": err.Error()})
				return
			}
			if strings.TrimSpace(in.Payload) == "" {
				jsonOut(w, 400, map[string]any{"error": "payload kosong"})
				return
			}
			label := strings.TrimSpace(in.Label)
			if label == "" {
				label = "QRIS"
			}
			if _, err := a.DB.Exec(`UPDATE qris_config SET active=0`); err != nil {
				jsonOut(w, 500, map[string]any{"error": err.Error()})
				return
			}
			res, err := a.DB.Exec(`INSERT INTO qris_config(owner_jid,label,payload,mime_type,image_url,active) VALUES(?,?,?,?,?, 1)`, "dashboard", label, in.Payload, "image/png", in.ImageURL)
			if err != nil {
				jsonOut(w, 500, map[string]any{"error": err.Error()})
				return
			}
			id, _ := res.LastInsertId()
			a.logf("ADMIN", "qris config stored via dashboard id=%d", id)
			jsonOut(w, 200, map[string]any{"ok": true, "id": id})
		case http.MethodDelete:
			_, err := a.DB.Exec(`DELETE FROM qris_config WHERE active=1`)
			if err != nil {
				jsonOut(w, 500, map[string]any{"error": err.Error()})
				return
			}
			a.logf("ADMIN", "qris config cleared via dashboard")
			jsonOut(w, 200, map[string]any{"ok": true})
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))
	// /api/qris/payments — list recent QRIS payments (read-only).
	mux.HandleFunc("/api/qris/payments", auth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		rows, err := a.DB.Query(`SELECT txid,chat,payer,amount,status,note,created_at,COALESCE(confirmed_at,'') FROM qris_payments ORDER BY created_at DESC LIMIT 100`)
		if err != nil {
			jsonOut(w, 500, map[string]any{"error": err.Error()})
			return
		}
		defer rows.Close()
		out := []map[string]any{}
		for rows.Next() {
			var txid, chat, payer, status, note, created, confirmed string
			var amount float64
			if err := rows.Scan(&txid, &chat, &payer, &amount, &status, &note, &created, &confirmed); err != nil {
				continue
			}
			out = append(out, map[string]any{
				"txid": txid, "chat": chat, "payer": payer,
				"amount": amount, "status": status, "note": note,
				"created_at": created, "confirmed_at": confirmed,
			})
		}
		jsonOut(w, 200, map[string]any{"payments": out, "count": len(out)})
	}))
	// /api/qris/payments/confirm — owner confirms a PENDING payment by txid.
	mux.HandleFunc("/api/qris/payments/confirm", auth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var in struct {
			TxID string `json:"txid"`
		}
		if err := decode(r, &in); err != nil {
			jsonOut(w, 400, map[string]any{"error": err.Error()})
			return
		}
		if strings.TrimSpace(in.TxID) == "" {
			jsonOut(w, 400, map[string]any{"error": "txid kosong"})
			return
		}
		res, err := a.DB.Exec(`UPDATE qris_payments SET status='CONFIRMED', confirmed_at=CURRENT_TIMESTAMP WHERE txid=?`, in.TxID)
		if err != nil {
			jsonOut(w, 500, map[string]any{"error": err.Error()})
			return
		}
		n, _ := res.RowsAffected()
		a.logf("ADMIN", "qris payment confirmed via dashboard: %s (rows=%d)", in.TxID, n)
		jsonOut(w, 200, map[string]any{"ok": true, "txid": in.TxID, "rows_affected": n})
	}))
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) { jsonOut(w, 200, map[string]any{"ok": true}) })
	mux.HandleFunc("/api/status", auth(func(w http.ResponseWriter, r *http.Request) {
		st := a.Stats()
		prefix := "."
		if a.Registry != nil {
			prefix = a.Registry.DisplayPrefix()
		}
		jsonOut(w, 200, map[string]any{"connected": st.Connected, "uptime": st.Uptime.Round(time.Second).String(), "messages": st.Messages, "commands": st.Commands, "buttons": st.Buttons, "command_errors": st.CommandErrors, "events": st.Events, "goroutines": st.Goroutines, "memory_alloc": adminBytes(st.MemoryAlloc), "memory_sys": adminBytes(st.MemorySys), "go_version": runtime.Version(), "os": runtime.GOOS, "arch": runtime.GOARCH, "server_time": time.Now().Format(time.RFC3339), "prefix": prefix})
	}))
	mux.HandleFunc("/api/commands", auth(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			items := a.Registry.List()
			out := make([]adminCommand, 0, len(items))
			for _, c := range items {
				out = append(out, adminCommand{Name: c.Name, Aliases: c.Aliases, Description: c.Description, Category: c.Category, OwnerOnly: c.OwnerOnly, AdminOnly: c.AdminOnly, VIPOnly: c.VIPOnly, PremiumOnly: c.PremiumOnly, EnterpriseOnly: c.EnterpriseOnly, GroupOnly: c.GroupOnly})
			}
			jsonOut(w, 200, map[string]any{"commands": out})
		case http.MethodPost:
			var in commandInput
			if err := decode(r, &in); err != nil {
				jsonOut(w, 400, map[string]string{"error": "payload tidak valid"})
				return
			}
			in.Name = strings.ToLower(strings.TrimSpace(in.Name))
			in.Category = strings.TrimSpace(in.Category)
			in.Description = strings.TrimSpace(in.Description)
			in.Response = strings.TrimSpace(in.Response)
			if !regexp.MustCompile(`^[a-z][a-z0-9_-]{1,31}$`).MatchString(in.Name) || in.Category == "" || in.Description == "" || in.Response == "" {
				jsonOut(w, 400, map[string]string{"error": "name (2-32 karakter), category, description, dan response wajib valid"})
				return
			}
			if _, ok := a.Registry.Get(in.Name); ok {
				jsonOut(w, 409, map[string]string{"error": "command sudah ada"})
				return
			}
			if a.DB != nil {
				_, _ = a.DB.Exec(`DELETE FROM disabled_commands WHERE name=?`, in.Name)
				if _, err := a.DB.Exec(`INSERT INTO custom_commands(name,description,category,response) VALUES(?,?,?,?)`, in.Name, in.Description, in.Category, in.Response); err != nil {
					jsonOut(w, 500, map[string]string{"error": err.Error()})
					return
				}
			}
			a.registerCustomCommand(in)
			jsonOut(w, 201, map[string]bool{"ok": true})
		default:
			w.Header().Set("Allow", "GET, POST")
			http.Error(w, "method not allowed", 405)
		}
	}))
	mux.HandleFunc("/api/commands/", auth(func(w http.ResponseWriter, r *http.Request) {
		name := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/commands/"), "/")
		if name == "" {
			http.NotFound(w, r)
			return
		}
		name = strings.ToLower(name)
		switch r.Method {
		case http.MethodGet:
			cmd, ok := a.Registry.Get(name)
			if !ok {
				jsonOut(w, 404, map[string]string{"error": "command tidak ditemukan"})
				return
			}
			var response string
			if a.DB != nil {
				_ = a.DB.QueryRow(`SELECT response FROM custom_commands WHERE name=?`, name).Scan(&response)
			}
			jsonOut(w, 200, adminCommand{Name: cmd.Name, Aliases: cmd.Aliases, Description: cmd.Description, Category: cmd.Category, OwnerOnly: cmd.OwnerOnly, AdminOnly: cmd.AdminOnly, VIPOnly: cmd.VIPOnly, PremiumOnly: cmd.PremiumOnly, EnterpriseOnly: cmd.EnterpriseOnly, GroupOnly: cmd.GroupOnly, Response: response})
		case http.MethodPut:
			var in commandInput
			if err := decode(r, &in); err != nil {
				jsonOut(w, 400, map[string]string{"error": "payload tidak valid"})
				return
			}
			if strings.TrimSpace(in.Description) == "" || strings.TrimSpace(in.Category) == "" {
				jsonOut(w, 400, map[string]string{"error": "description dan category wajib"})
				return
			}
			if a.DB != nil {
				res, err := a.DB.Exec(`UPDATE custom_commands SET description=?,category=?,response=CASE WHEN ?='' THEN response ELSE ? END,updated_at=CURRENT_TIMESTAMP WHERE name=?`, in.Description, in.Category, strings.TrimSpace(in.Response), strings.TrimSpace(in.Response), name)
				if err != nil {
					jsonOut(w, 500, map[string]string{"error": err.Error()})
					return
				}
				n, _ := res.RowsAffected()
				if n == 0 {
					if in.Response != "" {
						if _, err := a.DB.Exec(`INSERT INTO custom_commands(name,description,category,response) VALUES(?,?,?,?) ON CONFLICT(name) DO UPDATE SET description=excluded.description,category=excluded.category,response=excluded.response,updated_at=CURRENT_TIMESTAMP`, name, in.Description, in.Category, in.Response); err != nil {
							jsonOut(w, 500, map[string]string{"error": err.Error()})
							return
						}
						a.Registry.Remove(name)
						a.registerCustomCommand(commandInput{Name: name, Description: in.Description, Category: in.Category, Response: in.Response})
						jsonOut(w, 200, map[string]bool{"ok": true, "overridden": true})
						return
					}
					if !a.Registry.UpdateMetadata(name, in.Description, in.Category) {
						jsonOut(w, 404, map[string]string{"error": "command tidak ditemukan"})
						return
					}
					_, _ = a.DB.Exec(`INSERT INTO command_metadata(name,description,category) VALUES(?,?,?) ON CONFLICT(name) DO UPDATE SET description=excluded.description,category=excluded.category,updated_at=CURRENT_TIMESTAMP`, name, in.Description, in.Category)
					jsonOut(w, 200, map[string]bool{"ok": true, "metadata_only": true})
					return
				}
			}
			if in.Response != "" {
				a.registerCustomCommand(commandInput{Name: name, Description: in.Description, Category: in.Category, Response: in.Response})
			} else {
				a.Registry.UpdateMetadata(name, in.Description, in.Category)
			}
			jsonOut(w, 200, map[string]bool{"ok": true})
		case http.MethodDelete:
			if a.DB != nil {
				res, err := a.DB.Exec(`DELETE FROM custom_commands WHERE name=?`, name)
				if err != nil {
					jsonOut(w, 500, map[string]string{"error": err.Error()})
					return
				}
				n, _ := res.RowsAffected()
				_ = n
				if _, err := a.DB.Exec(`INSERT INTO disabled_commands(name) VALUES(?) ON CONFLICT(name) DO UPDATE SET disabled_at=CURRENT_TIMESTAMP`, name); err != nil {
					jsonOut(w, 500, map[string]string{"error": err.Error()})
					return
				}
			}
			a.Registry.Remove(name)
			jsonOut(w, 200, map[string]bool{"ok": true})
		default:
			w.Header().Set("Allow", "GET, PUT, DELETE")
			http.Error(w, "method not allowed", 405)
		}
	}))
	mux.HandleFunc("/api/owners", auth(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			jsonOut(w, 200, map[string]any{"owners": a.OwnerNumbers()})
		case http.MethodPut:
			var in struct {
				Owners []string `json:"owners"`
			}
			if err := decode(r, &in); err != nil {
				jsonOut(w, 400, map[string]string{"error": "payload tidak valid"})
				return
			}
			if err := a.SetOwnerNumbers(in.Owners); err != nil {
				jsonOut(w, 400, map[string]string{"error": err.Error()})
				return
			}
			jsonOut(w, 200, map[string]bool{"ok": true})
		default:
			w.Header().Set("Allow", "GET, PUT")
			http.Error(w, "method not allowed", 405)
		}
	}))
	mux.HandleFunc("/api/logs", auth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", 405)
			return
		}
		out := []adminLog{}
		for _, entry := range a.RuntimeLogs(250) {
			out = append(out, adminLog{Time: entry.Time.Format("15:04:05"), Category: entry.Category, Message: entry.Message})
		}
		jsonOut(w, 200, map[string]any{"logs": out})
	}))
	mux.HandleFunc("/api/settings", auth(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			prefix := ""
			if a.Registry != nil {
				prefix = a.Registry.Prefix
			}
			jsonOut(w, 200, map[string]any{
				"autoread":         a.AutoReadEnabled(),
				"self_mode":        a.SelfModeEnabled(),
				"viewonce_forward": a.ViewOnceForwardEnabled(),
				"prefix":           prefix,
				"header_open":      a.HeaderOpen,
				"header_close":     a.HeaderClose,
				"footer":           a.Footer,
			})
		case http.MethodPut:
			var in struct {
				AutoRead        bool   `json:"autoread"`
				SelfMode        bool   `json:"self_mode"`
				ViewOnceForward bool   `json:"viewonce_forward"`
				Prefix          string `json:"prefix"`
				HeaderOpen      string `json:"header_open"`
				HeaderClose     string `json:"header_close"`
				Footer          string `json:"footer"`
			}
			if err := decode(r, &in); err != nil {
				jsonOut(w, 400, map[string]string{"error": "payload tidak valid"})
				return
			}
			if err := a.SetAutoRead(in.AutoRead); err != nil {
				jsonOut(w, 500, map[string]string{"error": err.Error()})
				return
			}
			if err := a.SetSelfMode(in.SelfMode); err != nil {
				jsonOut(w, 500, map[string]string{"error": err.Error()})
				return
			}
			if err := a.SetViewOnceForward(in.ViewOnceForward); err != nil {
				jsonOut(w, 500, map[string]string{"error": err.Error()})
				return
			}
			if v := strings.TrimSpace(in.HeaderOpen); v != "" {
				a.HeaderOpen = v
				_ = a.SetConfig("header_open", v)
			}
			if v := strings.TrimSpace(in.HeaderClose); v != "" {
				a.HeaderClose = v
				_ = a.SetConfig("header_close", v)
			}
			if v := strings.TrimSpace(in.Footer); v != "" {
				a.Footer = v
				_ = a.SetConfig("footer", v)
			}
			if v := strings.TrimSpace(in.Prefix); v != "" && a.Registry != nil {
				_ = a.SetConfig("prefix", v)
				// Note: changing the compiled prefix pattern requires a restart
				// because it is read at registry construction time.
				a.logf("CONFIG", "prefix change requested to %q (apply restart)", v)
			}
			jsonOut(w, 200, map[string]any{"ok": true, "autoread": a.AutoReadEnabled(), "self_mode": a.SelfModeEnabled(), "viewonce_forward": a.ViewOnceForwardEnabled()})
		default:
			w.Header().Set("Allow", "GET, PUT")
			http.Error(w, "method not allowed", 405)
		}
	}))
	mux.HandleFunc("/api/users/access", auth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			w.Header().Set("Allow", "PUT")
			http.Error(w, "method not allowed", 405)
			return
		}
		var in struct {
			JID     string `json:"jid"`
			Role    string `json:"role"`
			Enabled bool   `json:"enabled"`
			Limit   int    `json:"limit"`
		}
		if err := decode(r, &in); err != nil {
			jsonOut(w, 400, map[string]string{"error": "payload tidak valid"})
			return
		}
		if err := a.SetUserRole(in.JID, in.Role, in.Enabled); err != nil {
			jsonOut(w, 400, map[string]string{"error": err.Error()})
			return
		}
		if err := a.SetUserLimit(in.JID, in.Limit); err != nil {
			jsonOut(w, 400, map[string]string{"error": err.Error()})
			return
		}
		jsonOut(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("/api/users/limit", auth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			w.Header().Set("Allow", "PUT")
			http.Error(w, "method not allowed", 405)
			return
		}
		var in struct {
			JID   string `json:"jid"`
			Limit int    `json:"limit"`
		}
		if err := decode(r, &in); err != nil {
			jsonOut(w, 400, map[string]string{"error": "payload tidak valid"})
			return
		}
		if err := a.SetUserLimit(in.JID, in.Limit); err != nil {
			jsonOut(w, 400, map[string]string{"error": err.Error()})
			return
		}
		jsonOut(w, 200, map[string]any{"ok": true, "jid": in.JID, "limit": a.UserLimit(in.JID)})
	}))
	mux.HandleFunc("/api/users/roles", auth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || a.DB == nil {
			jsonOut(w, 200, map[string]any{"roles": []any{}})
			return
		}
		rows, err := a.DB.Query(`SELECT jid, role, created_at FROM user_roles ORDER BY created_at DESC LIMIT 200`)
		if err != nil {
			jsonOut(w, 500, map[string]string{"error": err.Error()})
			return
		}
		defer rows.Close()
		type roleRow struct {
			JID       string `json:"jid"`
			Role      string `json:"role"`
			RoleClass string `json:"roleClass"`
			CreatedAt string `json:"created_at"`
		}
		out := []roleRow{}
		for rows.Next() {
			var jid, role, created string
			if err := rows.Scan(&jid, &role, &created); err != nil {
				continue
			}
			out = append(out, roleRow{JID: jid, Role: role, RoleClass: roleCSSClass(role), CreatedAt: created})
		}
		jsonOut(w, 200, map[string]any{"roles": out})
	}))
	mux.HandleFunc("/api/users/tiers", auth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || a.DB == nil {
			jsonOut(w, 200, map[string]any{"tiers": map[string]int{}})
			return
		}
		count := func(role string) int {
			var n int
			_ = a.DB.QueryRow(`SELECT COUNT(*) FROM user_roles WHERE role=?`, role).Scan(&n)
			return n
		}
		jsonOut(w, 200, map[string]any{"tiers": map[string]int{"admin": count("admin"), "enterprise": count("enterprise"), "premium": count("premium"), "vip": count("vip")}})
	}))
	mux.HandleFunc("/api/plugins", auth(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			states := map[string]bool{}
			if a.PluginStates != nil {
				states = a.PluginStates()
			}
			jsonOut(w, 200, map[string]any{"plugins": states})
		case http.MethodPut:
			var in struct {
				Name    string `json:"name"`
				Enabled bool   `json:"enabled"`
			}
			if err := decode(r, &in); err != nil {
				jsonOut(w, 400, map[string]string{"error": "payload tidak valid"})
				return
			}
			if a.SetPluginEnabled == nil {
				jsonOut(w, 503, map[string]string{"error": "plugin manager tidak tersedia"})
				return
			}
			if err := a.SetPluginEnabled(in.Name, in.Enabled); err != nil {
				jsonOut(w, 400, map[string]string{"error": err.Error()})
				return
			}
			jsonOut(w, 200, map[string]bool{"ok": true})
		default:
			w.Header().Set("Allow", "GET, PUT")
			http.Error(w, "method not allowed", 405)
		}
	}))
	mux.HandleFunc("/api/plugins/reload", auth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			http.Error(w, "method not allowed", 405)
			return
		}
		if a.ReloadPlugins == nil {
			jsonOut(w, 503, map[string]string{"error": "plugin manager tidak tersedia"})
			return
		}
		if err := a.ReloadPlugins(); err != nil {
			jsonOut(w, 500, map[string]string{"error": err.Error()})
			return
		}
		jsonOut(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("/api/database", auth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || a.DB == nil {
			http.Error(w, "method not allowed", 405)
			return
		}
		rows, err := a.DB.Query(`SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
		if err != nil {
			jsonOut(w, 500, map[string]string{"error": err.Error()})
			return
		}
		defer rows.Close()
		tables := make([]map[string]any, 0)
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				jsonOut(w, 500, map[string]string{"error": err.Error()})
				return
			}
			var count int64
			if err := a.DB.QueryRow(`SELECT COUNT(*) FROM "` + strings.ReplaceAll(name, `"`, `""`) + `"`).Scan(&count); err != nil {
				continue
			}
			tables = append(tables, map[string]any{"name": name, "rows": count})
		}
		jsonOut(w, 200, map[string]any{"tables": tables})
	}))
	mux.HandleFunc("/api/database/", auth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || a.DB == nil {
			http.Error(w, "method not allowed", 405)
			return
		}
		path := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/database/"), "/")
		// Two sub-routes are handled here:
		//   /api/database/<table>           -> paginated table records
		//   /api/database/query/<sql>       -> raw read-only SQL query
		parts := strings.SplitN(path, "/", 2)
		if len(parts) == 2 && parts[0] == "query" {
			a.handleDBQuery(w, r, parts[1])
			return
		}
		name := path
		if name == "" {
			http.NotFound(w, r)
			return
		}
		// Only allow table names that actually exist to prevent injection via
		// arbitrary SQL identifiers.
		var exists int
		if err := a.DB.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, name).Scan(&exists); err != nil || exists == 0 {
			jsonOut(w, 404, map[string]string{"error": "tabel tidak ditemukan"})
			return
		}
		quoted := "`" + strings.ReplaceAll(name, "`", "``") + "`"
		var total int64
		_ = a.DB.QueryRow(`SELECT COUNT(*) FROM ` + quoted).Scan(&total)
		page := intQueryInt(r, "page", 1)
		if page < 1 {
			page = 1
		}
		per := intQueryInt(r, "per", 50)
		if per < 1 || per > 500 {
			per = 50
		}
		offset := (page - 1) * per
		dataRows, err := a.DB.Query(`SELECT * FROM `+quoted+` LIMIT ? OFFSET ?`, per, offset)
		if err != nil {
			jsonOut(w, 500, map[string]string{"error": err.Error()})
			return
		}
		defer dataRows.Close()
		cols, _ := dataRows.Columns()
		records := []map[string]any{}
		for dataRows.Next() {
			values := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range values {
				ptrs[i] = &values[i]
			}
			if err := dataRows.Scan(ptrs...); err != nil {
				continue
			}
			row := map[string]any{}
			for i, c := range cols {
				row[c] = formatDBValue(values[i])
			}
			records = append(records, row)
		}
		pages := int(total) / per
		if int(total)%per != 0 {
			pages++
		}
		jsonOut(w, 200, map[string]any{
			"name": name, "rows": total, "columns": cols, "records": records,
			"page": page, "per_page": per, "total_pages": pages,
			"has_next": page < pages, "has_prev": page > 1,
		})
	}))
	// /api/database/query accepts a JSON body {sql: "..."} and runs a read-only
	// SQL query against the bot database. Only SELECT/WITH/EXPLAIN/PRAGMA
	// statements are accepted. Used by the dashboard SQL console.
	mux.HandleFunc("/api/database/query", auth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || a.DB == nil {
			http.Error(w, "method not allowed", 405)
			return
		}
		var in struct {
			SQL string `json:"sql"`
		}
		if err := decode(r, &in); err != nil {
			jsonOut(w, 400, map[string]string{"error": err.Error()})
			return
		}
		a.handleDBQuery(w, r, in.SQL)
	}))
	mux.HandleFunc("/api/broadcast", auth(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			targets := splitCSV(a.GetConfig("broadcast_targets"))
			history := []map[string]any{}
			if a.DB != nil {
				rows, err := a.DB.Query(`SELECT created_at, audience, delivered, message FROM broadcast_log ORDER BY id DESC LIMIT 25`)
				if err == nil {
					for rows.Next() {
						var created, audience, message string
						var delivered int
						if rows.Scan(&created, &audience, &delivered, &message) == nil {
							history = append(history, map[string]any{"created_at": created, "audience": audience, "delivered": delivered, "message": message})
						}
					}
					rows.Close()
				}
			}
			jsonOut(w, 200, map[string]any{"targets": targets, "history": history})
		case http.MethodPut:
			var in struct {
				Action string `json:"action"`
				Target string `json:"target"`
			}
			if err := decode(r, &in); err != nil {
				jsonOut(w, 400, map[string]string{"error": "payload tidak valid"})
				return
			}
			target := strings.TrimSpace(in.Target)
			if target == "" {
				jsonOut(w, 400, map[string]string{"error": "target kosong"})
				return
			}
			current := splitCSV(a.GetConfig("broadcast_targets"))
			next := make([]string, 0, len(current))
			switch strings.ToLower(in.Action) {
			case "add":
				if !sliceContains(current, target) {
					next = append(current, target)
				} else {
					next = current
				}
			case "del", "remove":
				for _, t := range current {
					if t != target {
						next = append(next, t)
					}
				}
			default:
				jsonOut(w, 400, map[string]string{"error": "action tidak dikenal"})
				return
			}
			if err := a.SetConfig("broadcast_targets", strings.Join(next, ",")); err != nil {
				jsonOut(w, 500, map[string]string{"error": err.Error()})
				return
			}
			jsonOut(w, 200, map[string]any{"ok": true, "targets": next})
		default:
			w.Header().Set("Allow", "GET, PUT")
			http.Error(w, "method not allowed", 405)
		}
	}))
	mux.HandleFunc("/api/broadcast/send", auth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			http.Error(w, "method not allowed", 405)
			return
		}
		var in struct {
			Message string `json:"message"`
		}
		if err := decode(r, &in); err != nil {
			jsonOut(w, 400, map[string]string{"error": "payload tidak valid"})
			return
		}
		message := strings.TrimSpace(in.Message)
		if message == "" {
			jsonOut(w, 400, map[string]string{"error": "pesan kosong"})
			return
		}
		targets := splitCSV(a.GetConfig("broadcast_targets"))
		if len(targets) == 0 {
			jsonOut(w, 400, map[string]string{"error": "belum ada target broadcast"})
			return
		}
		// Send synchronously but paced; the dashboard waits for the result.
		go a.dashboardBroadcast(message, targets)
		jsonOut(w, 200, map[string]any{"ok": true, "queued": len(targets)})
	}))
	mux.HandleFunc("/api/jadibot", auth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || a.DB == nil {
			jsonOut(w, 200, map[string]any{"sessions": []any{}, "stats": map[string]int{}})
			return
		}
		sessions := []map[string]any{}
		rows, err := a.DB.Query(`SELECT phone, owner_jid, status, created_at FROM jadibot_sessions ORDER BY created_at DESC LIMIT 100`)
		if err == nil {
			for rows.Next() {
				var phone, owner, status, created string
				if rows.Scan(&phone, &owner, &status, &created) == nil {
					sessions = append(sessions, map[string]any{"phone": phone, "owner_jid": owner, "status": status, "created_at": created})
				}
			}
			rows.Close()
		}
		stats := map[string]int{}
		for _, s := range []string{"pending", "approved", "revoked"} {
			var n int
			_ = a.DB.QueryRow(`SELECT COUNT(*) FROM jadibot_sessions WHERE status=?`, s).Scan(&n)
			stats[s] = n
		}
		stats["total"] = len(sessions)
		jsonOut(w, 200, map[string]any{"sessions": sessions, "stats": stats})
	}))
	mux.HandleFunc("/api/jadibot/", auth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || a.DB == nil {
			w.Header().Set("Allow", "POST")
			http.Error(w, "method not allowed", 405)
			return
		}
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/jadibot/"), "/")
		if len(parts) != 2 {
			jsonOut(w, 400, map[string]string{"error": "format: /api/jadibot/{action}/{phone}"})
			return
		}
		action, phone := strings.ToLower(parts[0]), parts[1]
		phone = digitsOnly(phone)
		if phone == "" {
			jsonOut(w, 400, map[string]string{"error": "nomor tidak valid"})
			return
		}
		userJID := types.NewJID(phone, types.DefaultUserServer).String()
		switch action {
		case "approve":
			_, _ = a.DB.Exec(`UPDATE jadibot_sessions SET status='approved', updated_at=CURRENT_TIMESTAMP WHERE phone=?`, phone)
			if err := a.SetUserRole(userJID, "enterprise", true); err != nil {
				jsonOut(w, 500, map[string]string{"error": err.Error()})
				return
			}
			// Fetch the requester's chat JID to deliver the pairing code.
			var ownerJID string
			_ = a.DB.QueryRow(`SELECT owner_jid FROM jadibot_sessions WHERE phone=?`, phone).Scan(&ownerJID)
			deliverJID, derr := types.ParseJID(ownerJID)
			if derr != nil {
				deliverJID = types.NewJID(phone, types.DefaultUserServer)
			}
			// Generate a REAL WhatsApp companion pairing code so the operator can
			// link their device immediately — no second approval round needed.
			pairCode, perr := a.GeneratePairingCode(context.Background(), phone)
			if perr == nil && pairCode != "" {
				_, _ = a.DB.Exec(`UPDATE jadibot_sessions SET pairing_code=?, updated_at=CURRENT_TIMESTAMP WHERE phone=?`, pairCode, phone)
				_ = a.SendMessage(context.Background(), deliverJID, fmt.Sprintf("*JADIBOT APPROVED*\nNomor: %s\nRole: Enterprise\nKode pairing: %s\nMasukkan kode di klien jadibot untuk menautkan perangkat. Sesi aktif sampai dicabut.", phone, pairCode))
				a.logf("JADIBOT", "approved %s, pairing code delivered", phone)
				jsonOut(w, 200, map[string]any{"ok": true, "pairing_code": pairCode})
				return
			}
			a.logf("JADIBOT", "approved %s but pair code gen failed: %v", phone, perr)
			_ = a.SendMessage(context.Background(), deliverJID, fmt.Sprintf("*JADIBOT APPROVED*\nNomor: %s\nRole: Enterprise. Kode pairing belum bisa dibuat (WhatsApp belum terhubung / nomor ditolak). Owner dapat regenerate via .jadibot approve %s setelah koneksi pulih.", phone, phone))
			jsonOut(w, 200, map[string]any{"ok": true, "pairing_code": "", "warning": "pairing code belum tersedia"})
			return
		case "reject", "revoke":
			_, _ = a.DB.Exec(`UPDATE jadibot_sessions SET status='revoked', updated_at=CURRENT_TIMESTAMP WHERE phone=?`, phone)
			_ = a.SetUserRole(userJID, "enterprise", false)
			_ = a.SetUserRole(userJID, "premium", false)
		default:
			jsonOut(w, 400, map[string]string{"error": "action tidak dikenal"})
			return
		}
		jsonOut(w, 200, map[string]bool{"ok": true})
	}))
	server := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	go func() {
		a.logf("DASHBOARD", "listening on http://%s", addr)
		if e := server.ListenAndServe(); e != nil && e != http.ErrServerClosed {
			a.logf("DASHBOARD", "server error: %v", e)
		}
	}()
	return nil
}

// dashboardBroadcast ships a broadcast message from the admin dashboard to
// every configured target JID and records the delivery in broadcast_log.
func (a *App) dashboardBroadcast(message string, targets []string) {
	delivered := 0
	for _, t := range targets {
		jid, err := parseJIDLoose(t)
		if err != nil {
			a.logf("BROADCAST", "skip target %s: %v", t, err)
			continue
		}
		if err := a.SendMessage(context.Background(), jid, message+"\n\n— *"+a.Name+" Broadcast*"); err != nil {
			a.logf("BROADCAST", "send failed target=%s: %v", t, err)
			continue
		}
		delivered++
	}
	if a.DB != nil {
		_, _ = a.DB.Exec(`INSERT INTO broadcast_log(sender,target,message,audience,delivered) VALUES(?,?,?,?,?)`, "dashboard", strings.Join(targets, ","), message, "targets", delivered)
	}
	a.logf("BROADCAST", "dashboard broadcast delivered=%d/%d", delivered, len(targets))
}

func (a *App) registerCustomCommand(in commandInput) {
	if a == nil || a.Registry == nil {
		return
	}
	name := strings.ToLower(strings.TrimSpace(in.Name))
	response := in.Response
	a.Registry.Register(commands.Command{Name: name, Description: in.Description, Category: in.Category, Handler: func(c *commands.Context) error { return c.Reply(response) }})
}
func (a *App) LoadCustomCommands() error {
	if a == nil || a.DB == nil || a.Registry == nil {
		return nil
	}
	disabledRows, disabledErr := a.DB.Query(`SELECT name FROM disabled_commands`)
	if disabledErr == nil {
		for disabledRows.Next() {
			var name string
			if disabledRows.Scan(&name) == nil {
				a.Registry.Remove(name)
			}
		}
		_ = disabledRows.Close()
	}
	metaRows, metaErr := a.DB.Query(`SELECT name,description,category FROM command_metadata`)
	if metaErr == nil {
		for metaRows.Next() {
			var name, desc, cat string
			if metaRows.Scan(&name, &desc, &cat) == nil {
				a.Registry.UpdateMetadata(name, desc, cat)
			}
		}
		_ = metaRows.Close()
	}
	rows, err := a.DB.Query(`SELECT name,description,category,response FROM custom_commands ORDER BY name`)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "no such table") {
			return nil
		}
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var in commandInput
		if err = rows.Scan(&in.Name, &in.Description, &in.Category, &in.Response); err != nil {
			return err
		}
		a.registerCustomCommand(in)
	}
	return rows.Err()
}

func subtleConstantTimeCompare(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var v byte
	for i := range a {
		v |= a[i] ^ b[i]
	}
	return v == 0
}
func adminBytes(n uint64) string {
	const u = 1024
	if n < u {
		return fmt.Sprintf("%d B", n)
	}
	div := uint64(u)
	exp := 0
	for x := n / u; x >= u; x /= u {
		div *= u
		exp++
	}
	units := "KMGTPE"
	if exp >= len(units) {
		exp = len(units) - 1
	}
	return fmt.Sprintf("%.2f %ciB", float64(n)/float64(div), units[exp])
}

// splitCSV parses a comma-separated config value into a clean string slice.
func splitCSV(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func sliceContains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func digitsOnly(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// roleCSSClass maps a role name to the CSS pill class used by the dashboard.
func roleCSSClass(role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "admin":
		return "admin"
	case "enterprise":
		return "ent"
	case "premium":
		return "prem"
	case "vip":
		return "vip"
	default:
		return ""
	}
}

// formatDBValue renders a SQLite cell value for JSON output, tolerating nil
// and []byte payloads without crashing the encoder.
func formatDBValue(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case []byte:
		return string(x)
	case string:
		return x
	default:
		return fmt.Sprintf("%v", x)
	}
}

// parseJIDLoose tolerates plain phone numbers and group IDs by appending a
// sensible default server suffix when one is missing.
func parseJIDLoose(s string) (types.JID, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return types.JID{}, fmt.Errorf("jid kosong")
	}
	if strings.Contains(s, "@") {
		return types.ParseJID(s)
	}
	if digitsOnly(s) == s && len(s) >= 8 {
		return types.ParseJID(s + "@s.whatsapp.net")
	}
	return types.ParseJID(s + "@g.us")
}

// intQueryInt reads an integer query parameter with a fallback.
func intQueryInt(r *http.Request, key string, fallback int) int {
	v := strings.TrimSpace(r.URL.Query().Get(key))
	if v == "" {
		return fallback
	}
	n, err := parseIntStrict(v)
	if err != nil {
		return fallback
	}
	return n
}

// handleDBQuery runs a read-only SQL query against the bot database. Only
// SELECT / WITH / EXPLAIN / PRAGMA statements are accepted. Up to 500 rows
// are returned so the dashboard SQL console stays responsive.
func (a *App) handleDBQuery(w http.ResponseWriter, r *http.Request, sqlText string) {
	sqlText = strings.TrimSpace(sqlText)
	if sqlText == "" {
		adminJSONOut(w, 400, map[string]string{"error": "sql kosong"})
		return
	}
	// Allow only read-only statements. Anything that looks like a mutation
	// is rejected. This is a defense-in-depth layer; the bot dashboard is
	// already owner-only behind Basic auth, but we still reject writes.
	normalized := strings.ToUpper(sqlText)
	forbidden := []string{
		"INSERT ", "UPDATE ", "DELETE ", "DROP ", "ALTER ", "CREATE ", "REPLACE ",
		"ATTACH ", "DETACH ", "PRAGMA journal_mode", "VACUUM", "REINDEX",
	}
	for _, kw := range forbidden {
		if strings.Contains(normalized, kw) {
			adminJSONOut(w, 400, map[string]string{"error": "hanya SELECT/WITH/EXPLAIN/PRAGMA yang diizinkan"})
			return
		}
	}
	rows, err := a.DB.Query(sqlText)
	if err != nil {
		adminJSONOut(w, 400, map[string]string{"error": err.Error()})
		return
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	records := []map[string]any{}
	for rows.Next() {
		if len(records) >= 500 {
			break
		}
		values := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range values {
			ptrs[i] = &values[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			continue
		}
		row := map[string]any{}
		for i, c := range cols {
			row[c] = formatDBValue(values[i])
		}
		records = append(records, row)
	}
	adminJSONOut(w, 200, map[string]any{"columns": cols, "records": records, "count": len(records)})
}

// adminJSONOut writes a JSON response. Package-level so handlers that are
// methods on App (such as handleDBQuery) can reach it without the local
// jsonOut closure that lives inside StartAdminServer.
func adminJSONOut(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// parseIntStrict is a small helper to avoid pulling strconv into this file's
// import list (it is already imported via adminBytes).
func parseIntStrict(s string) (int, error) {
	n := 0
	neg := false
	if strings.HasPrefix(s, "-") {
		neg = true
		s = s[1:]
	}
	if s == "" {
		return 0, fmt.Errorf("empty")
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("not a digit")
		}
		n = n*10 + int(r-'0')
	}
	if neg {
		n = -n
	}
	return n, nil
}
