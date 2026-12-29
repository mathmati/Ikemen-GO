$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Windows.Forms
$picker = New-Object System.Windows.Forms.OpenFileDialog
$picker.Title = 'Choose trusted fighter and stage ZIPs to share with the whole room'
$picker.Multiselect = $true
$picker.Filter = 'Content archives (*.zip)|*.zip'
if ($picker.ShowDialog() -ne [Windows.Forms.DialogResult]::OK) { exit }
$folder = Join-Path $PSScriptRoot 'Add-ons'
[System.IO.Directory]::CreateDirectory($folder) | Out-Null
foreach ($item in $picker.FileNames) {
    $dest = Join-Path $folder ([System.IO.Path]::GetFileName($item))
    if (-not (Test-Path -LiteralPath $dest)) {
        [IO.File]::Copy($item, $dest, $false)
    }
}
[Windows.Forms.MessageBox]::Show('Start Host.cmd to load these files. Move ZIPs out of Add-ons to remove them. Existing files were kept.', 'Quick Match') | Out-Null
