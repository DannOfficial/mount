

use std::collections::BTreeMap;
use std::fs;
use std::io::Write;
use std::path::{Path, PathBuf};

use flate2::write::GzEncoder;
use flate2::Compression;
use sha2::{Digest, Sha256};

fn main() {
    let args: Vec<String> = std::env::args().skip(1).collect();
    if args.is_empty() {
        eprintln!("usage: mount-assets <static-root>... [--out manifest.json] [--check]");
        std::process::exit(2);
    }
    let check = args.iter().any(|a| a == "--check");
    let out_flag = args.iter().position(|a| a == "--out");
    let manifest_path = match out_flag {
        Some(i) => match args.get(i + 1) {
            Some(path) if !path.starts_with("--") => Some(path.clone()),
            _ => { eprintln!("--out membutuhkan path file manifest"); std::process::exit(2); }
        },
        None => None,
    };
    
    let mut roots: Vec<PathBuf> = Vec::new();
    let mut skip_next = false;
    for a in &args {
        if skip_next {
            skip_next = false;
            continue;
        }
        if a == "--check" {
            continue;
        }
        if a == "--out" {
            skip_next = true;
            continue;
        }
        roots.push(PathBuf::from(a));
    }

    for root in &roots {
        if !root.is_dir() { eprintln!("static root tidak ditemukan atau bukan direktori: {}", root.display()); std::process::exit(1); }
    }

    let mut manifest: BTreeMap<String, ManifestEntry> = BTreeMap::new();
    let mut total_before = 0u64;
    let mut total_after = 0u64;
    let mut dirty = 0usize;
    let mut files = Vec::new();
    for root in &roots {
        collect_files(root, &mut files);
    }
    files.sort();
    for path in files {
        let rel = display_rel(&path, &roots);
        let bytes = match fs::read(&path) {
            Ok(b) => b,
            Err(err) => {
                eprintln!("read {}: {}", rel, err);
                std::process::exit(1);
            }
        };
        let ext = path
            .extension()
            .and_then(|e| e.to_str())
            .unwrap_or("")
            .to_ascii_lowercase();
        let (payload, note): (Vec<u8>, &str) = if ext == "css" {
            (minify_css(&bytes), "minified+gz")
        } else if ext == "js" || ext == "svg" {
            (bytes.clone(), "gz")
        } else {
            continue;
        };
        let gz = gzip(&payload);
        if check {
            let existing = fs::read(format!("{}.gz", path.display())).unwrap_or_default();
            if ext == "css" && payload != bytes {
                dirty += 1;
                println!("CHANGED {} (not minified)", rel);
            }
            if existing != gz {
                dirty += 1;
                println!("STALE {}.gz", rel);
            }
            continue;
        }
        if ext == "css" && payload != bytes {
            if let Err(err) = fs::write(&path, &payload) {
                eprintln!("write {}: {}", rel, err);
                std::process::exit(1);
            }
        }
        let gz_path = format!("{}.gz", path.display());
        if let Err(err) = fs::write(&gz_path, &gz) {
            eprintln!("write {}.gz: {}", rel, err);
            std::process::exit(1);
        }
        let hash = hex(&Sha256::digest(&payload));
        total_before += bytes.len() as u64;
        total_after += gz.len() as u64;
        manifest.insert(
            rel.clone(),
            ManifestEntry {
                sha256: hash,
                original: bytes.len(),
                served: gz.len(),
                note: note.to_string(),
            },
        );
    }
    if check {
        if dirty > 0 {
            eprintln!("{} asset(s) need processing; run scripts/build-assets.sh", dirty);
            std::process::exit(1);
        }
        println!("all assets up to date");
        return;
    }
    let saved = if total_before > 0 {
        100.0 - (total_after as f64 / total_before as f64) * 100.0
    } else {
        0.0
    };
    let manifest_json = render_manifest(&manifest, total_before, total_after, saved);
    match &manifest_path {
        Some(p) => {
            if let Err(err) = fs::write(p, manifest_json) {
                eprintln!("write manifest {}: {}", p, err);
                std::process::exit(1);
            }
        }
        None => println!("{}", manifest_json),
    }
    println!(
        "mount-assets: {} files, wire size {} -> {} bytes ({:.1}% saved)",
        manifest.len(),
        total_before,
        total_after,
        saved
    );
}

struct ManifestEntry {
    sha256: String,
    original: usize,
    served: usize,
    note: String,
}

fn render_manifest(
    entries: &BTreeMap<String, ManifestEntry>,
    total_before: u64,
    total_after: u64,
    saved: f64,
) -> String {
    let mut out = String::from("{\n  \\\"total_original\\\": ");
    out.push_str(&total_before.to_string());
    out.push_str(",\n  \\\"total_gzip\\\": ");
    out.push_str(&total_after.to_string());
    out.push_str(&format!(",\n  \\\"saved_percent\\\": {:.1},\n  \\\"files\\\": {{\n", saved));
    for (i, (key, value)) in entries.iter().enumerate() {
        out.push_str("    ");
        out.push_str(&json_quote(key));
        out.push_str(": {\\\"sha256\\\": ");
        out.push_str(&json_quote(&value.sha256));
        out.push_str(&format!(", \\\"original\\\": {}, \\\"gzip\\\": {}, \\\"processing\\\": ", value.original, value.served));
        out.push_str(&json_quote(&value.note));
        out.push_str(if i + 1 == entries.len() { "}\\n" } else { "},\\n" });
    }
    out.push_str("  }\n}\n");
    out
}

fn json_quote(value: &str) -> String {
    let mut out = String::from("\\\"");
    for ch in value.chars() {
        match ch {
            '\\\"' => out.push_str("\\\\\\\""),
            '\\\\' => out.push_str("\\\\\\\\"),
            '\\n' => out.push_str("\\\\n"),
            '\\r' => out.push_str("\\\\r"),
            '\\t' => out.push_str("\\\\t"),
            c if c < ' ' => out.push_str(&format!("\\\\u{:04x}", c as u32)),
            c => out.push(c),
        }
    }
    out.push('\\\"');
    out
}
fn collect_files(dir: &Path, out: &mut Vec<PathBuf>) {
    let Ok(entries) = fs::read_dir(dir) else {
        return;
    };
    for entry in entries.flatten() {
        let path = entry.path();
        if path.is_dir() {
            collect_files(&path, out);
        } else {
            out.push(path);
        }
    }
}

fn display_rel(path: &Path, roots: &[PathBuf]) -> String {
    for root in roots {
        if let Ok(rel) = path.strip_prefix(root) {
            return format!("{}/{}", root.display(), rel.display());
        }
    }
    path.display().to_string()
}

fn minify_css(input: &[u8]) -> Vec<u8> {
    let mut out = Vec::with_capacity(input.len());
    let mut i = 0;
    let mut in_string: Option<u8> = None;
    while i < input.len() {
        let b = input[i];
        if let Some(q) = in_string {
            out.push(b);
            if b == b'\\' && i + 1 < input.len() {
                out.push(input[i + 1]);
                i += 2;
                continue;
            }
            if b == q {
                in_string = None;
            }
            i += 1;
            continue;
        }
        if b == b'"' || b == b'\'' {
            in_string = Some(b);
            out.push(b);
            i += 1;
            continue;
        }
        if b == b'/' && i + 1 < input.len() && input[i + 1] == b'*' {
            i += 2;
            while i + 1 < input.len() && !(input[i] == b'*' && input[i + 1] == b'/') {
                i += 1;
            }
            i = (i + 2).min(input.len());
            continue;
        }
        if b.is_ascii_whitespace() {
            let mut j = i;
            while j < input.len() && input[j].is_ascii_whitespace() {
                j += 1;
            }
            let prev = out.last().copied().unwrap_or(b'{');
            let next = input.get(j).copied().unwrap_or(b'}');
            let keep = !prev.is_ascii_whitespace()
                && !matches!(prev, b'{' | b'}' | b';' | b':' | b',' | b'>' | b'(' | b')')
                && !matches!(next, b'{' | b'}' | b';' | b':' | b',' | b'>' | b'(' | b')');
            if keep {
                out.push(b' ');
            }
            i = j;
            continue;
        }
        out.push(b);
        i += 1;
    }
    while matches!(out.last(), Some(b) if b.is_ascii_whitespace()) {
        out.pop();
    }
    out
}

fn gzip(data: &[u8]) -> Vec<u8> {
    let mut enc = GzEncoder::new(Vec::new(), Compression::best());
    enc.write_all(data).expect("gzip write");
    enc.finish().expect("gzip finish")
}

fn hex(bytes: &[u8]) -> String {
    let mut s = String::with_capacity(bytes.len() * 2);
    for b in bytes {
        s.push_str(&format!("{:02x}", b));
    }
    s
}

#[cfg(test)]
mod tests {
 use super::*;
 use flate2::read::GzDecoder;
 use std::io::Read;
 #[test] fn css_minifier_keeps_strings_and_valid_media_rules() {
  let input = br#"/* comment */ @media (max-width: 600px) { .x { content: "a  b"; color: red; } }"#;
  let output = String::from_utf8(minify_css(input)).unwrap();
  assert!(output.contains("@media(max-width:600px)"));
  assert!(output.contains(r#"content:"a  b""#));
  assert!(!output.contains("comment"));
 }
 #[test] fn gzip_output_round_trips() {
  let original = b"mount store rust asset pipeline";
  let compressed = gzip(original);
  let mut decoder = GzDecoder::new(compressed.as_slice());
  let mut decoded = Vec::new();
  decoder.read_to_end(&mut decoded).unwrap();
  assert_eq!(decoded, original);
 }
}
