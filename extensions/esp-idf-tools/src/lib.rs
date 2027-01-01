mod binary;
use zed_extension_api as zed;

struct EspIdf;

impl zed::Extension for EspIdf {
    fn new() -> Self {
        Self
    }

    fn language_server_command(
        &mut self,
        id: &zed::LanguageServerId,
        worktree: &zed::Worktree,
    ) -> zed::Result<zed::Command> {
        if !worktree
            .read_text_file("CMakeLists.txt")
            .is_ok_and(|s| s.contains("project.cmake"))
        {
            return Err("Open the ESP-IDF project root containing CMakeLists.txt in Zed.".into());
        }
        let command = binary::resolve(id, worktree).inspect_err(|err| {
            zed::set_language_server_installation_status(
                id,
                &zed::LanguageServerInstallationStatus::Failed(err.clone()),
            );
        })?;
        Ok(zed::Command {
            command,
            args: vec!["lsp".into(), "--auto".into()],
            env: worktree.shell_env(),
        })
    }
}

zed::register_extension!(EspIdf);
