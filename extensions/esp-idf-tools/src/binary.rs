use sha2::{Digest, Sha256};
use std::fs;
use std::path::Path;
use zed_extension_api::{
    self as zed, Architecture, LanguageServerInstallationStatus as Status, Os,
};

const VERSION: &str = env!("CARGO_PKG_VERSION");
const SUMS: &str = include_str!("../SHA256SUMS");

fn asset(platform: (Os, Architecture)) -> zed::Result<&'static str> {
    match platform {
        (Os::Linux, Architecture::X8664) => Ok("espctl-linux-amd64"),
        (Os::Linux, Architecture::Aarch64) => Ok("espctl-linux-arm64"),
        _ => Err(
            "ESP-IDF Tools requires Linux x86_64 or ARM64. On Windows, open the project in WSL2."
                .into(),
        ),
    }
}

fn compatible(output: &[u8]) -> bool {
    std::str::from_utf8(output).is_ok_and(|text| text.trim() == format!("espctl {VERSION}"))
}

pub fn resolve(id: &zed::LanguageServerId, worktree: &zed::Worktree) -> zed::Result<String> {
    let name = asset(zed::current_platform())?;
    if let Some(path) = worktree.which("espctl") {
        let local = Path::new(&path);
        if local.is_absolute()
            && !local.starts_with(worktree.root_path())
            && zed::process::Command::new(&path)
                .arg("version")
                .output()
                .is_ok_and(|out| out.status == Some(0) && compatible(&out.stdout))
        {
            return Ok(path);
        }
    }

    let checksum = SUMS
        .lines()
        .filter_map(|line| line.split_once("  "))
        .find(|(_, file)| *file == name)
        .ok_or_else(|| format!("No SHA-256 for {name}"))?
        .0;
    let path = format!("{name}-{VERSION}");
    verified_install(Path::new(&path), checksum, |temp| {
        zed::set_language_server_installation_status(id, &Status::Downloading);
        let url = format!(
            "https://github.com/DavidJackso/zed-esp-idf/releases/download/v{VERSION}/{name}"
        );
        zed::download_file(
            &url,
            temp.to_str().unwrap(),
            zed::DownloadedFileType::Uncompressed,
        )
        .map_err(|e| {
            format!(
                "Cannot download {url}: {e}. Install espctl {VERSION} on PATH to use it offline."
            )
        })
    })?;
    zed::make_file_executable(&path)?;
    Ok(path)
}

fn verified_install(
    path: &Path,
    checksum: &str,
    download: impl FnOnce(&Path) -> zed::Result<()>,
) -> zed::Result<()> {
    let valid =
        |p: &Path| fs::read(p).is_ok_and(|data| format!("{:x}", Sha256::digest(data)) == checksum);
    if valid(path) {
        return Ok(());
    }
    // Never launch a partial download, even if a previous attempt was interrupted.
    let temp = path.with_extension("part");
    let result = download(&temp).and_then(|_| {
        if !valid(&temp) {
            return Err("espctl SHA-256 mismatch. Refusing to run the downloaded binary.".into());
        }
        fs::rename(&temp, path).map_err(|e| format!("Cannot cache espctl: {e}"))
    });
    if result.is_err() {
        let _ = fs::remove_file(temp);
    }
    result
}

#[cfg(test)]
mod tests {
    use super::*;
    #[test]
    fn supported_platforms_have_pins() {
        for arch in [Architecture::X8664, Architecture::Aarch64] {
            let name = asset((Os::Linux, arch)).unwrap();
            assert!(SUMS
                .lines()
                .any(|s| s.ends_with(name) && s.split_whitespace().next().unwrap().len() == 64));
        }
        assert!(asset((Os::Windows, Architecture::X8664)).is_err());
        assert!(compatible(b"espctl 0.2.0\n"));
        assert!(!compatible(b"espctl 0.1.0"));
    }

    #[test]
    fn verify_before_install_and_on_reuse() {
        let dir = std::env::temp_dir().join(format!("esp-idf-cache-{}", std::process::id()));
        fs::create_dir(&dir).unwrap();
        let path = dir.join("espctl-0.2.0");
        let sum = format!("{:x}", Sha256::digest(b"release"));
        let install = || {
            verified_install(&path, &sum, |p| {
                fs::write(p, b"release").map_err(|e| e.to_string())
            })
        };
        install().unwrap();
        verified_install(&path, &sum, |_| panic!("re-downloaded cached binary")).unwrap();
        fs::write(&path, b"corrupt").unwrap();
        assert!(verified_install(&path, &sum, |_| Err("offline".into())).is_err());
        assert!(verified_install(&path, &sum, |p| {
            fs::write(p, b"bad").unwrap();
            Ok(())
        })
        .is_err());
        assert!(!path.with_extension("part").exists());
        install().unwrap();
        assert_eq!(fs::read(&path).unwrap(), b"release");
        fs::remove_dir_all(dir).unwrap();
    }
}
