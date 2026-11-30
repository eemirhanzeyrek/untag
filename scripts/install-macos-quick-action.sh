#!/usr/bin/env bash
set -euo pipefail

WORKFLOW_NAME="Strip Metadata with untag.workflow"
SERVICES_DIR="${HOME}/Library/Services"
WORKFLOW_DIR="${SERVICES_DIR}/${WORKFLOW_NAME}"
IN_PLACE=false

usage() {
  cat <<EOF
Usage: $(basename "$0") [options]

Installs a macOS Finder Quick Action ("Strip Metadata with untag") into
~/Library/Services so you can right-click files or folders in Finder to
strip hidden metadata without opening the terminal.

Options:
  --in-place    Configure the Quick Action to overwrite files in-place (default: safe *_clean copies)
  --uninstall   Remove the installed Quick Action
  -h, --help    Show this help message
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --uninstall)
      if [[ -d "$WORKFLOW_DIR" ]]; then
        rm -rf "$WORKFLOW_DIR"
        echo "Removed Quick Action: $WORKFLOW_DIR"
      else
        echo "Quick Action is not installed."
      fi
      exit 0
      ;;
    --in-place)
      IN_PLACE=true
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "Unknown option: $1" >&2
      usage
      exit 1
      ;;
  esac
done

if [[ "$(uname -s)" != "Darwin" ]]; then
  echo "Error: Finder Quick Actions are only supported on macOS." >&2
  exit 1
fi

UNTAG_FLAGS=""
if [[ "$IN_PLACE" == "true" ]]; then
  UNTAG_FLAGS="--in-place"
fi

mkdir -p "${WORKFLOW_DIR}/Contents"

cat > "${WORKFLOW_DIR}/Contents/Info.plist" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>NSServices</key>
	<array>
		<dict>
			<key>NSBackgroundColorName</key>
			<string>background</string>
			<key>NSIconName</key>
			<string>NSActionTemplate</string>
			<key>NSMenuItem</key>
			<dict>
				<key>default</key>
				<string>Strip Metadata with untag</string>
			</dict>
			<key>NSMessage</key>
			<string>runWorkflowAsService</string>
			<key>NSRequiredContext</key>
			<dict>
				<key>NSApplicationIdentifier</key>
				<string>com.apple.finder</string>
			</dict>
			<key>NSSendFileTypes</key>
			<array>
				<string>public.item</string>
			</array>
		</dict>
	</array>
</dict>
</plist>
PLIST

SHELL_CMD="export PATH=\"/opt/homebrew/bin:/usr/local/bin:\$HOME/go/bin:\$PATH\"
if ! command -v untag &gt;/dev/null 2&gt;&amp;1; then
  osascript -e 'display notification \"Install untag first: brew install eemirhanzeyrek/tap/untag\" with title \"untag not found\"'
  exit 1
fi
OUTPUT=\$(untag ${UNTAG_FLAGS} \"\$@\" 2&gt;&amp;1)
STATUS=\$?
if [ \$STATUS -eq 0 ]; then
  osascript -e 'display notification \"Selected files cleaned and verified.\" with title \"untag\"'
else
  osascript -e 'display notification \"Some files could not be cleaned.\" with title \"untag\"'
fi"

cat > "${WORKFLOW_DIR}/Contents/document.wflow" <<WFLOW
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>AMApplicationBuild</key>
	<string>523</string>
	<key>AMApplicationVersion</key>
	<string>2.10</string>
	<key>AMDocumentVersion</key>
	<string>2</string>
	<key>actions</key>
	<array>
		<dict>
			<key>action</key>
			<dict>
				<key>AMAccepts</key>
				<dict>
					<key>Container</key>
					<string>List</string>
					<key>Optional</key>
					<true/>
					<key>Types</key>
					<array>
						<string>com.apple.cocoa.string</string>
					</array>
				</dict>
				<key>AMActionVersion</key>
				<string>2.0.3</string>
				<key>AMApplication</key>
				<array>
					<string>Automator</string>
				</array>
				<key>AMParameterProperties</key>
				<dict>
					<key>COMMAND_STRING</key>
					<dict/>
					<key>CheckedForUserDefaultShell</key>
					<dict/>
					<key>inputMethod</key>
					<dict/>
					<key>shell</key>
					<dict/>
					<key>source</key>
					<dict/>
				</dict>
				<key>AMProvides</key>
				<dict>
					<key>Container</key>
					<string>List</string>
					<key>Types</key>
					<array>
						<string>com.apple.cocoa.string</string>
					</array>
				</dict>
				<key>ActionBundlePath</key>
				<string>/System/Library/Automator/Run Shell Script.action</string>
				<key>ActionName</key>
				<string>Run Shell Script</string>
				<key>ActionParameters</key>
				<dict>
					<key>COMMAND_STRING</key>
					<string>${SHELL_CMD}</string>
					<key>CheckedForUserDefaultShell</key>
					<true/>
					<key>inputMethod</key>
					<integer>1</integer>
					<key>shell</key>
					<string>/bin/zsh</string>
					<key>source</key>
					<string></string>
				</dict>
				<key>BundleIdentifier</key>
				<string>com.apple.RunShellScript</string>
				<key>CFBundleVersion</key>
				<string>2.0.3</string>
				<key>CanShowSelectedItemsWhenRun</key>
				<false/>
				<key>CanShowWhenRun</key>
				<true/>
				<key>Category</key>
				<array>
					<string>AMCategoryUtilities</string>
				</array>
				<key>Class Name</key>
				<string>RunShellScriptAction</string>
				<key>InputUUID</key>
				<string>4C1B8D6E-1A2B-4C3D-8E4F-5A6B7C8D9E0F</string>
				<key>Keywords</key>
				<array>
					<string>Shell</string>
					<string>Script</string>
					<string>Command</string>
					<string>Run</string>
					<string>Unix</string>
				</array>
				<key>OutputUUID</key>
				<string>5D2C9E7F-2B3C-4D4E-9F5A-6B7C8D9E0F1A</string>
				<key>UUID</key>
				<string>6E3D0F8A-3C4D-4E5F-A06B-7C8D9E0F1A2B</string>
				<key>UnlocalizedApplications</key>
				<array>
					<string>Automator</string>
				</array>
			</dict>
		</dict>
	</array>
	<key>connectors</key>
	<dict/>
	<key>workflowMetaData</key>
	<dict>
		<key>applicationBundleID</key>
		<string>com.apple.finder</string>
		<key>applicationBundleIDsByPath</key>
		<dict>
			<key>/System/Library/CoreServices/Finder.app</key>
			<string>com.apple.finder</string>
		</dict>
		<key>applicationPath</key>
		<string>/System/Library/CoreServices/Finder.app</string>
		<key>applicationPaths</key>
		<array>
			<string>/System/Library/CoreServices/Finder.app</string>
		</array>
		<key>inputTypeIdentifier</key>
		<string>com.apple.Automator.fileSystemObject</string>
		<key>outputTypeIdentifier</key>
		<string>com.apple.Automator.nothing</string>
		<key>presentationMode</key>
		<integer>15</integer>
		<key>processesInput</key>
		<integer>0</integer>
		<key>serviceApplicationBundleID</key>
		<string>com.apple.finder</string>
		<key>serviceApplicationPath</key>
		<string>/System/Library/CoreServices/Finder.app</string>
		<key>serviceInputTypeIdentifier</key>
		<string>com.apple.Automator.fileSystemObject</string>
		<key>serviceOutputTypeIdentifier</key>
		<string>com.apple.Automator.nothing</string>
		<key>serviceProcessesInput</key>
		<integer>0</integer>
		<key>systemImageName</key>
		<string>NSActionTemplate</string>
		<key>useAutomaticInputType</key>
		<integer>0</integer>
		<key>workflowTypeIdentifier</key>
		<string>com.apple.Automator.servicesMenu</string>
	</dict>
</dict>
</plist>
WFLOW

echo "✓ Installed macOS Finder Quick Action: ${WORKFLOW_DIR}"
echo "  Right-click any file or folder in Finder → Quick Actions → Strip Metadata with untag"
