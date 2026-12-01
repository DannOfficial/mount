use std::collections::BTreeMap;
use std::fs;
use std::io::Read;
use std::path::{Path, PathBuf};
use std::process::{Command, Stdio};
use std::time::{SystemTime, UNIX_EPOCH};

struct Ctx {
    root: PathBuf,
    env: BTreeMap<String, String>,
}

fn main() {
    let args: Vec<String> = std::env::args().skip(1).collect();
    if args.is_empty() {
        usage();
        std::process::exit(2);
    }
    let root = find_root();
    let env = load_env(&root);
    let ctx = Ctx { root, env };
    let cmd = args[0].as_str();
    let rest = &args[1..];
    let ok = match cmd {
        "build" => cmd_build(&ctx),
        "run" => cmd_run(&ctx),
        "start" => cmd_start(&ctx),
        "stop" => cmd_stop(&ctx),
        "restart" => cmd_restart(&ctx),
        "status" => cmd_status(&ctx),
        "health" => cmd_health(&ctx),
        "logs" => cmd_logs(&ctx, rest),
        "assets" => cmd_assets(&ctx),
        "bot" => cmd_bot(&ctx, rest),
        "gate" => cmd_gate(&ctx, rest),
        "maintenance" => cmd_maintenance(&ctx, rest),
        "payment" => cmd_payment(&ctx, rest),
        "payout" => cmd_payout(&ctx, rest),
        "db" => cmd_db(&ctx, rest),
        "env" => cmd_env(&ctx),
        "deploy" => cmd_deploy(&ctx, rest),
        "help" | "--help" | "-h" => {
            usage();
            true
        }
        other => {
            eprintln!("perintah tidak dikenal: {other}");
            usage();
            false
        }
    };
    if !ok {
        std::process::exit(1);
    }
}

fn usage() {
    println!(
        "mountctl — kontrol penuh MOUNT STORE (Rust control plane)

USAGE: mountctl <perintah> [argumen]

  build              kompilasi binary server Go (CGO sqlite)
  run                jalankan server di foreground
  start              start server sebagai daemon (pid file + log)
  stop               hentikan daemon server
  restart            stop lalu start daemon
  status             proses + /healthz + /readyz + status bot + gate
  health             cek /healthz dan /readyz
  logs [N]           N baris terakhir log server (default 40)
  assets             jalankan pipeline asset Rust (minify + gzip + manifest)
  bot start|stop|restart|status   kontrol Bot WhatsApp lewat API kontrol
  gate on|off        aktifkan/nonaktifkan gerbang Cloudflare /cf seluruh situs
  maintenance on|off aktifkan/nonaktifkan mode maintenance
  payment qris|local  mode pembayaran utama (QRIS MOUNT STORE vs manual)
  payout products|list|create <hp> <id_produk>
                     pencairan saldo ke GoPay via hotelmurah.com
  db backup          backup database SQLite (+WAL) ke storage/backups
  env                audit kelengkapan .env
  deploy [pesan]     assets + build + git commit + push (Vercel auto-deploy)"
    );
}

fn find_root() -> PathBuf {
    let mut dir = std::env::current_dir().unwrap_or_else(|_| PathBuf::from("."));
    loop {
        if dir.join("go.mod").exists() && dir.join("cmd").is_dir() {
            return dir;
        }
        if !dir.pop() {
            break;
        }
    }
    eprintln!("jalankan mountctl dari dalam direktori proyek MOUNT STORE");
    std::process::exit(2);
}

fn load_env(root: &Path) -> BTreeMap<String, String> {
    let mut map = BTreeMap::new();
    if let Ok(text) = fs::read_to_string(root.join(".env")) {
        for line in text.lines() {
            let line = line.trim();
            if line.is_empty() || line.starts_with('#') {
                continue;
            }
            if let Some((key, value)) = line.split_once('=') {
                let key = key.trim().to_string();
                let mut value = value.trim().to_string();
                if (value.starts_with('"') && value.ends_with('"') && value.len() >= 2)
                    || (value.starts_with('\'') && value.ends_with('\'') && value.len() >= 2)
                {
                    value = value[1..value.len() - 1].to_string();
                }
                map.insert(key, value);
            }
        }
    }
    for (key, value) in std::env::vars() {
        map.insert(key, value);
    }
    map
}

fn env_value(ctx: &Ctx, key: &str, fallback: &str) -> String {
    ctx.env.get(key).cloned().unwrap_or_else(|| fallback.to_string())
}

fn app_url(ctx: &Ctx) -> String {
    let url = env_value(ctx, "APP_URL", "http://localhost:3000");
    url.trim_end_matches('/').to_string()
}

fn control_token(ctx: &Ctx) -> Option<String> {
    let secret = ctx.env.get("APP_SECRET")?;
    if secret.is_empty() {
        return None;
    }
    Some(hex_hmac_sha256(secret.as_bytes(), b"mountctl"))
}

fn hex_hmac_sha256(key: &[u8], message: &[u8]) -> String {
    let block = 64usize;
    let mut key = key.to_vec();
    if key.len() > block {
        key = sha256(&key).to_vec();
    }
    while key.len() < block {
        key.push(0u8);
    }
    let mut outer = Vec::with_capacity(block);
    let mut inner = Vec::with_capacity(block);
    for byte in key.iter() {
        outer.push(byte ^ 0x5cu8);
        inner.push(byte ^ 0x36u8);
    }
    inner.extend_from_slice(message);
    let inner_hash = sha256(&inner);
    outer.extend_from_slice(&inner_hash);
    sha256(&outer).iter().map(|b| format!("{b:02x}")).collect()
}

fn sha256(data: &[u8]) -> [u8; 32] {
    let mut h: [u32; 8] = [
        0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a, 0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19,
    ];
    let mut k = [
        0x428a2f98u32, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5, 0x3956c25b, 0x59f111f1, 0x923f82a4, 0xab1c5ed5,
        0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3, 0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174,
        0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc, 0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
        0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7, 0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967,
        0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13, 0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85,
        0xa2bfe8a1, 0xa81a664b, 0xc24b8b70, 0xc76c51a3, 0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070,
        0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5, 0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3,
        0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208, 0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2,
    ];
    let mut message = data.to_vec();
    let bit_len = (data.len() as u64) * 8;
    message.push(0x80u8);
    while message.len() % 64 != 56 {
        message.push(0u8);
    }
    message.extend_from_slice(&bit_len.to_be_bytes());
    for chunk in message.chunks(64) {
        let mut w = [0u32; 64];
        for (i, word) in chunk.chunks(4).enumerate() {
            w[i] = u32::from_be_bytes([word[0], word[1], word[2], word[3]]);
        }
        for i in 16..64 {
            let s0 = w[i - 15].rotate_right(7) ^ w[i - 15].rotate_right(18) ^ (w[i - 15] >> 3);
            let s1 = w[i - 2].rotate_right(17) ^ w[i - 2].rotate_right(19) ^ (w[i - 2] >> 10);
            w[i] = w[i - 16]
                .wrapping_add(s0)
                .wrapping_add(w[i - 7])
                .wrapping_add(s1);
        }
        let (mut a, mut b, mut c, mut d, mut e, mut f, mut g, mut hh) =
            (h[0], h[1], h[2], h[3], h[4], h[5], h[6], h[7]);
        for i in 0..64 {
            let s1 = e.rotate_right(6) ^ e.rotate_right(11) ^ e.rotate_right(25);
            let ch = (e & f) ^ ((!e) & g);
            let temp1 = hh
                .wrapping_add(s1)
                .wrapping_add(ch)
                .wrapping_add(k[i])
                .wrapping_add(w[i]);
            let s0 = a.rotate_right(2) ^ a.rotate_right(13) ^ a.rotate_right(22);
            let maj = (a & b) ^ (a & c) ^ (b & c);
            let temp2 = s0.wrapping_add(maj);
            hh = g;
            g = f;
            f = e;
            e = d.wrapping_add(temp1);
            d = c;
            c = b;
            b = a;
            a = temp1.wrapping_add(temp2);
        }
        h[0] = h[0].wrapping_add(a);
        h[1] = h[1].wrapping_add(b);
        h[2] = h[2].wrapping_add(c);
        h[3] = h[3].wrapping_add(d);
        h[4] = h[4].wrapping_add(e);
        h[5] = h[5].wrapping_add(f);
        h[6] = h[6].wrapping_add(g);
        h[7] = h[7].wrapping_add(hh);
    }
    let mut out = [0u8; 32];
    for (i, value) in h.iter().enumerate() {
        out[i * 4..i * 4 + 4].copy_from_slice(&value.to_be_bytes());
    }
    out
}

fn pid_file(ctx: &Ctx) -> PathBuf {
    ctx.root.join("storage/mountctl.pid")
}

fn log_file(ctx: &Ctx) -> PathBuf {
    ctx.root.join("storage/server.log")
}

fn binary_path(ctx: &Ctx) -> PathBuf {
    ctx.root.join("bin/mountstore")
}

fn server_pid(ctx: &Ctx) -> Option<u32> {
    let text = fs::read_to_string(pid_file(ctx)).ok()?;
    let pid: u32 = text.trim().parse().ok()?;
    if fs::metadata(format!("/proc/{pid}/status")).is_ok() {
        Some(pid)
    } else {
        None
    }
}

fn run_logged(ctx: &Ctx, program: &str, args: &[&str], env: &[(&str, &str)]) -> bool {
    let mut command = Command::new(program);
    command.args(args).current_dir(&ctx.root);
    for (key, value) in env {
        command.env(key, value);
    }
    match command.status() {
        Ok(status) => {
            if status.success() {
                true
            } else {
                eprintln!("{program} gagal dengan status {status}");
                false
            }
        }
        Err(err) => {
            eprintln!("tidak bisa menjalankan {program}: {err}");
            false
        }
    }
}

fn cmd_build(ctx: &Ctx) -> bool {
    println!("[mountctl] build server Go → {}", binary_path(ctx).display());
    fs::create_dir_all(ctx.root.join("bin")).ok();
    let cgo = env_value(ctx, "CGO_ENABLED", "1");
    run_logged(ctx, "go", &["build", "-o", "bin/mountstore", "./cmd/server"], &[("CGO_ENABLED", cgo.as_str())])
}

fn spawn_server(ctx: &Ctx, detach: bool) -> bool {
    let port = env_value(ctx, "PORT", "3000");
    let app_env = env_value(ctx, "APP_ENV", "production");
    let app_url = env_value(ctx, "APP_URL", &format!("http://localhost:{port}"));
    let log = fs::File::create(log_file(ctx)).ok();
    let mut command = Command::new(binary_path(ctx));
    command.current_dir(&ctx.root).env("PORT", &port).env("APP_ENV", &app_env).env("APP_URL", &app_url);
    for key in [
        "APP_SECRET", "DB_PATH", "ADMIN_EMAIL", "ADMIN_PASSWORD", "ADMIN_NAME",
        "GOOGLE_CLIENT_ID", "GOOGLE_CLIENT_SECRET", "GOOGLE_REDIRECT_URL",
        "SMTP_HOST", "SMTP_PORT", "SMTP_USERNAME", "SMTP_PASSWORD", "SMTP_FROM_EMAIL", "SMTP_FROM_NAME",
        "DIGIFLAZZ_USERNAME", "DIGIFLAZZ_API_KEY", "DIGIFLAZZ_BASE_URL", "DIGIFLAZZ_WEBHOOK_SECRET",
        "MIRACLE_GAMING_API_KEY", "MIRACLE_GAMING_BASE_URL",
        "PAYMENT_MODE", "QRIS_WEBHOOK_SECRET",
        "CLOUDFLARE_TURNSTILE_SITE_KEY", "CLOUDFLARE_TURNSTILE_SECRET_KEY", "CLOUDFLARE_TURNSTILE_EXPECTED_HOSTNAME",
        "WORKER_INTERVAL_SECONDS", "SYNC_INTERVAL_MINUTES", "TRUST_PROXY",
        "BOT_ENABLED", "BOT_NAME", "BOT_PREFIX", "BOT_TIMEZONE", "BOT_AUTH_MODE",
        "BOT_PHONE_NUMBER", "BOT_OWNER_NUMBERS", "BOT_ADMIN_NUMBERS", "BOT_DB", "BOT_WA_DB",
    ] {
        if let Some(value) = ctx.env.get(key) {
            command.env(key, value);
        }
    }
    if detach {
        command.stdin(Stdio::null()).stdout(Stdio::null()).stderr(Stdio::null());
        if log.is_some() {
            command.stdout(log.as_ref().unwrap().try_clone().ok().unwrap());
            command.stderr(log.as_ref().unwrap().try_clone().ok().unwrap());
        }
        match command.spawn() {
            Ok(child) => {
                let pid = child.id();
                let _ = fs::write(pid_file(ctx), pid.to_string());
                println!("[mountctl] server berjalan sebagai daemon (pid {pid}, port {port})");
                true
            }
            Err(err) => {
                eprintln!("[mountctl] gagal start daemon: {err}");
                false
            }
        }
    } else {
        println!("[mountctl] menjalankan server di foreground (port {port}) — Ctrl+C untuk berhenti");
        let status = command.status();
        matches!(status, Ok(s) if s.success())
    }
}

fn cmd_run(ctx: &Ctx) -> bool {
    if !binary_path(ctx).exists() && !cmd_build(ctx) {
        return false;
    }
    spawn_server(ctx, false)
}

fn cmd_start(ctx: &Ctx) -> bool {
    if let Some(pid) = server_pid(ctx) {
        println!("[mountctl] server sudah berjalan (pid {pid})");
        return true;
    }
    if !binary_path(ctx).exists() && !cmd_build(ctx) {
        return false;
    }
    fs::create_dir_all(ctx.root.join("storage")).ok();
    spawn_server(ctx, true)
}

fn cmd_stop(ctx: &Ctx) -> bool {
    match server_pid(ctx) {
        Some(pid) => {
            let stopped = Command::new("kill").arg(pid.to_string()).status().map(|s| s.success()).unwrap_or(false);
            if stopped {
                fs::remove_file(pid_file(ctx)).ok();
                println!("[mountctl] server dihentikan (pid {pid})");
            } else {
                eprintln!("[mountctl] gagal menghentikan pid {pid}");
            }
            stopped
        }
        None => {
            println!("[mountctl] server tidak berjalan");
            true
        }
    }
}

fn cmd_restart(ctx: &Ctx) -> bool {
    cmd_stop(ctx) && {
        std::thread::sleep(std::time::Duration::from_millis(1200));
        cmd_start(ctx)
    }
}

fn http_get(url: &str, token: Option<&str>) -> Option<(u16, String)> {
    let mut command = Command::new("curl");
    command.args(["-sSL", "-m", "12", "-w", "\n%{http_code}", url]);
    if let Some(token) = token {
        command.args(["-H", &format!("Authorization: Bearer {token}")]);
    }
    let output = command.output().ok()?;
    let text = String::from_utf8_lossy(&output.stdout).to_string();
    let mut lines = text.trim_end().rsplit_once('\n')?;
    let status = lines.1.trim().parse().ok()?;
    Some((status, lines.0.to_string()))
}

fn http_post(url: &str, body: &str, token: Option<&str>) -> Option<(u16, String)> {
    let mut command = Command::new("curl");
    command.args(["-sSL", "-m", "20", "-w", "\n%{http_code}", "-X", "POST", url, "-H", "Content-Type: application/json", "-d", body]);
    if let Some(token) = token {
        command.args(["-H", &format!("Authorization: Bearer {token}")]);
    }
    let output = command.output().ok()?;
    let text = String::from_utf8_lossy(&output.stdout).to_string();
    let (body_text, status_text) = text.trim_end().rsplit_once('\n')?;
    let status = status_text.trim().parse().ok()?;
    Some((status, body_text.to_string()))
}

fn control_get(ctx: &Ctx, path: &str) -> Option<(u16, String)> {
    let token = match control_token(ctx) {
        Some(token) => token,
        None => {
            eprintln!("[mountctl] APP_SECRET tidak ditemukan di .env — API kontrol tidak tersedia");
            return None;
        }
    };
    http_get(&format!("{}{}", app_url(ctx), path), Some(&token))
}

fn control_action(ctx: &Ctx, action: &str) -> bool {
    let token = match control_token(ctx) {
        Some(token) => token,
        None => {
            eprintln!("[mountctl] APP_SECRET tidak ditemukan di .env");
            return false;
        }
    };
    let body = format!("{{\"action\":\"{action}\"}}");
    match http_post(&format!("{}/api/v1/system/control", app_url(ctx)), &body, Some(&token)) {
        Some((status, body)) => {
            println!("{body}");
            status == 200 && body.contains("\"ok\":true")
        }
        None => {
            eprintln!("[mountctl] server tidak merespons di {}", app_url(ctx));
            false
        }
    }
}

fn cmd_status(ctx: &Ctx) -> bool {
    let mut ok = true;
    match server_pid(ctx) {
        Some(pid) => println!("proses    : berjalan (pid {pid})"),
        None => {
            println!("proses    : tidak berjalan");
            ok = false;
        }
    }
    if let Some((status, body)) = http_get(&format!("{}/healthz", app_url(ctx)), None) {
        println!("healthz   : {status} {body}");
        if status != 200 {
            ok = false;
        }
    } else {
        println!("healthz   : tidak terjangkau ({})", app_url(ctx));
        ok = false;
    }
    if let Some((status, body)) = control_get(ctx, "/api/v1/system/control") {
        if status == 200 {
            println!("kontrol   : {body}");
        } else {
            println!("kontrol   : {status} {body}");
            ok = false;
        }
    } else {
        println!("kontrol   : tidak tersedia");
        ok = false;
    }
    ok
}

fn cmd_health(ctx: &Ctx) -> bool {
    let mut ok = true;
    for path in ["/healthz", "/readyz"] {
        match http_get(&format!("{}{}", app_url(ctx), path), None) {
            Some((status, body)) => {
                println!("{path}: {status} {body}");
                if status != 200 {
                    ok = false;
                }
            }
            None => {
                println!("{path}: gagal terjangkau");
                ok = false;
            }
        }
    }
    ok
}

fn cmd_logs(ctx: &Ctx, rest: &[String]) -> bool {
    let count = rest.first().and_then(|value| value.parse::<usize>().ok()).unwrap_or(40);
    let path = log_file(ctx);
    if !path.exists() {
        println!("[mountctl] belum ada log di {}", path.display());
        return true;
    }
    let mut text = String::new();
    if let Ok(mut file) = fs::File::open(&path) {
        let _ = file.read_to_string(&mut text);
    }
    let lines: Vec<&str> = text.lines().collect();
    let start = lines.len().saturating_sub(count);
    for line in &lines[start..] {
        println!("{line}");
    }
    true
}

fn cmd_assets(ctx: &Ctx) -> bool {
    println!("[mountctl] pipeline asset (minify + gzip + manifest)");
    let tool = ctx.root.join("tools/perf/mount-assets/mount-assets");
    if !tool.exists() {
        println!("[mountctl] binary mount-assets belum ada — build dengan cargo build --release");
        return false;
    }
    run_logged(
        ctx,
        tool.to_str().unwrap_or("mount-assets"),
        &[
            ctx.root.join("web/static").to_str().unwrap_or("web/static"),
            ctx.root.join("public/static").to_str().unwrap_or("public/static"),
            "--out",
            ctx.root.join("web/static/asset-manifest.json").to_str().unwrap_or("asset-manifest.json"),
        ],
        &[],
    )
}

fn cmd_bot(ctx: &Ctx, rest: &[String]) -> bool {
    let action = rest.first().map(String::as_str).unwrap_or("status");
    match action {
        "start" | "stop" | "restart" => control_action(ctx, &format!("bot.{action}")),
        "status" => match control_get(ctx, "/api/v1/system/control") {
            Some((status, body)) => {
                println!("{body}");
                status == 200
            }
            None => false,
        },
        other => {
            eprintln!("gunakan: mountctl bot start|stop|restart|status (diterima: {other})");
            false
        }
    }
}

fn cmd_gate(ctx: &Ctx, rest: &[String]) -> bool {
    let action = rest.first().map(String::as_str).unwrap_or("status");
    match action {
        "on" | "off" => control_action(ctx, &format!("gate.{action}")),
        "status" => match control_get(ctx, "/api/v1/system/control") {
            Some((status, body)) => {
                println!("{body}");
                status == 200
            }
            None => false,
        },
        other => {
            eprintln!("gunakan: mountctl gate on|off|status (diterima: {other})");
            false
        }
    }
}

fn cmd_maintenance(ctx: &Ctx, rest: &[String]) -> bool {
    let action = rest.first().map(String::as_str).unwrap_or("status");
    match action {
        "on" | "off" => control_action(ctx, &format!("maintenance.{action}")),
        _ => cmd_status(ctx),
    }
}

fn cmd_payment(ctx: &Ctx, rest: &[String]) -> bool {
    let action = rest.first().map(String::as_str).unwrap_or("status");
    match action {
        "qris" | "local" => control_action(ctx, &format!("payment.{action}")),
        _ => cmd_status(ctx),
    }
}

fn cmd_payout(ctx: &Ctx, rest: &[String]) -> bool {
    let action = rest.first().map(String::as_str).unwrap_or("list");
    match action {
        "products" => control_action(ctx, "payout.products"),
        "list" => control_action(ctx, "payout.list"),
        "create" => {
            if rest.len() < 4 {
                eprintln!("gunakan: mountctl payout create <nomor-hp> <id-produk-gopay>");
                return false;
            }
            let phone = &rest[2];
            let product = &rest[3];
            let body = format!("{{\"action\":\"payout.create\",\"phone\":\"{phone}\",\"product_id\":\"{product}\"}}");
            match control_post(ctx, "/api/v1/system/control", &body) {
                Some((status, response)) => {
                    println!("{response}");
                    status == 200 && response.contains("\"ok\":true")
                }
                None => {
                    eprintln!("[mountctl] server tidak merespons");
                    false
                }
            }
        }
        other => {
            eprintln!("gunakan: mountctl payout products|list|create (diterima: {other})");
            false
        }
    }
}

fn control_post(ctx: &Ctx, path: &str, body: &str) -> Option<(u16, String)> {
    let token = match control_token(ctx) {
        Some(token) => token,
        None => {
            eprintln!("[mountctl] APP_SECRET tidak ditemukan di .env");
            return None;
        }
    };
    http_post(&format!("{}{}", app_url(ctx), path), body, Some(&token))
}

fn timestamp() -> String {
    let secs = SystemTime::now().duration_since(UNIX_EPOCH).map(|d| d.as_secs()).unwrap_or(0);
    let days = secs / 86400;
    let rem = secs % 86400;
    let (year, month, day) = civil_from_days(days as i64);
    format!("{year:04}-{month:02}-{day:02}T{h:02}{m:02}{s:02}Z", h = rem / 3600, m = (rem % 3600) / 60, s = rem % 60)
}

fn civil_from_days(z: i64) -> (i64, u32, u32) {
    let z = z + 719468;
    let era = if z >= 0 { z } else { z - 146096 } / 146097;
    let doe = (z - era * 146097) as u64;
    let yoe = (doe - doe / 1460 + doe / 36524 - doe / 146096) / 365;
    let y = yoe as i64 + era * 400;
    let doy = doe - (365 * yoe + yoe / 4 - yoe / 100);
    let mp = (5 * doy + 2) / 153;
    let d = (doy - (153 * mp + 2) / 5 + 1) as u32;
    let m = if mp < 10 { mp + 3 } else { mp - 9 } as u32;
    (if m <= 2 { y + 1 } else { y }, m, d)
}

fn cmd_db(ctx: &Ctx, rest: &[String]) -> bool {
    match rest.first().map(String::as_str).unwrap_or("backup") {
        "backup" => {
            let db_path = ctx.root.join(env_value(ctx, "DB_PATH", "storage/mount_store.db").trim_start_matches("./"));
            if !db_path.exists() {
                eprintln!("[mountctl] database tidak ditemukan di {}", db_path.display());
                return false;
            }
            let backup_dir = ctx.root.join("storage/backups");
            fs::create_dir_all(&backup_dir).ok();
            let name = format!("mount-store-{}.db", timestamp());
            let target = backup_dir.join(&name);
            if fs::copy(&db_path, &target).is_err() {
                eprintln!("[mountctl] gagal menyalin database");
                return false;
            }
            for suffix in ["-wal", "-shm"] {
                let mut source = db_path.clone().into_os_string();
                source.push(suffix);
                if Path::new(&source).exists() {
                    let mut dest = target.clone().into_os_string();
                    dest.push(suffix);
                    let _ = fs::copy(&source, &dest);
                }
            }
            let size = fs::metadata(&target).map(|m| m.len()).unwrap_or(0);
            println!("[mountctl] backup tersimpan: {} ({size} bytes)", target.display());
            true
        }
        other => {
            eprintln!("gunakan: mountctl db backup (diterima: {other})");
            false
        }
    }
}

fn cmd_env(ctx: &Ctx) -> bool {
    let required = [
        ("APP_SECRET", true),
        ("APP_URL", true),
        ("DB_PATH", false),
        ("ADMIN_EMAIL", false),
        ("ADMIN_PASSWORD", false),
        ("PAYMENT_MODE", true),
        ("QRIS_WEBHOOK_SECRET", false),
        ("CLOUDFLARE_TURNSTILE_SITE_KEY", false),
        ("CLOUDFLARE_TURNSTILE_SECRET_KEY", false),
        ("SMTP_HOST", false),
        ("SMTP_USERNAME", false),
        ("SMTP_PASSWORD", false),
        ("DIGIFLAZZ_USERNAME", false),
        ("DIGIFLAZZ_API_KEY", false),
        ("BOT_ENABLED", false),
        ("BOT_PHONE_NUMBER", false),
    ];
    let mut ok = true;
    println!("{:<38} {:<10} nilai", "VARIABEL", "STATUS");
    for (key, mandatory) in required {
        match ctx.env.get(key) {
            Some(value) if !value.is_empty() => {
                let preview = if value.len() > 28 {
                    format!("{}…", &value[..28])
                } else {
                    value.clone()
                };
                println!("{key:<38} {:<10} {preview}", "OK");
            }
            _ => {
                println!("{key:<38} {}", if mandatory { "WAJIB!" } else { "kosong" });
                if mandatory {
                    ok = false;
                }
            }
        }
    }
    ok
}

fn cmd_deploy(ctx: &Ctx, rest: &[String]) -> bool {
    let message = if rest.is_empty() {
        format!("chore: deploy {}", timestamp())
    } else {
        rest.join(" ")
    };
    if !cmd_assets(ctx) {
        eprintln!("[mountctl] pipeline asset gagal — deploy dibatalkan");
        return false;
    }
    if !cmd_build(ctx) {
        eprintln!("[mountctl] build gagal — deploy dibatalkan");
        return false;
    }
    run_logged(ctx, "git", &["add", "-A"], &[])
        && run_logged(ctx, "git", &["commit", "-m", &message], &[])
        && run_logged(ctx, "git", &["push", "origin", "HEAD"], &[])
        && {
            println!("[mountctl] terpush — Vercel auto-deploy berjalan");
            true
        }
}

#[cfg(test)]
mod tests {
 use super::*;
 #[test] fn sha256_matches_known_vector() {
  assert_eq!(sha256(b"abc").iter().map(|b| format!("{:02x}", b)).collect::<String>(), "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad");
 }
 #[test] fn hmac_sha256_matches_known_vector() {
  assert_eq!(hex_hmac_sha256(b"key", b"The quick brown fox jumps over the lazy dog"), "f7bc83f430538424b13298e6aa6fb143ef4d59a14946175997479dbc2d1a3cd8");
 }
}
