$env:Path="$PWD\.tools\go\bin;$env:Path"
Get-Content .env | ForEach-Object { if ($_ -match '^([A-Z_]+)=(.+)$') { Set-Item "Env:$($Matches[1])" $Matches[2] } }
go build -o .tools/api.exe .
if ($LASTEXITCODE -eq 0) { & .tools/api.exe }
