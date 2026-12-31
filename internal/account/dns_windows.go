package account

import (
	"context"
	"errors"
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

const resolverIP = "127.0.0.54"

var errDNSPolicy = errors.New("Short names: check Windows DNS policy")

func configureDNS(id string, connect, changeRule bool) error {
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		return errDNSPolicy
	}
	const script = `
 $ErrorActionPreference='Stop'
 $tag='TailMultiConnect:ShortNames'
 $ns=$env:TMC_SUFFIX
 function Remove-TmcRule { foreach ($r in Get-DnsClientNrptRule) { if ($r.Comment -eq $tag) { Remove-DnsClientNrptRule -Name $r.Name -Force } } }
 $adapter=Get-DnsClient -InterfaceAlias $env:TMC_ADAPTER -ErrorAction SilentlyContinue
 if ($env:TMC_CONNECT -eq 'true') {
   if (!$adapter -or ($adapter.ConnectionSpecificSuffix -and $adapter.ConnectionSpecificSuffix -ne $ns.Substring(1))) { throw 'Adapter suffix conflict' }
   if ($env:TMC_RULE -eq 'true') {
     $rules=Get-DnsClientNrptRule
     foreach ($r in $rules) {
       if ($r.Comment -eq $tag) { Remove-DnsClientNrptRule -Name $r.Name -Force }
       elseif ($r.Namespace -contains $ns) { throw 'Namespace conflict' }
     }
     Add-DnsClientNrptRule -Namespace $ns -NameServers $env:TMC_IP -Comment $tag
   }
   try {
     Set-DnsClient -InterfaceIndex $adapter.InterfaceIndex -ConnectionSpecificSuffix $ns.Substring(1)
   } catch {
     if ($env:TMC_RULE -eq 'true') {
       Remove-TmcRule
     }
     throw
   }
 } else {
   if ($env:TMC_RULE -eq 'true') {
     Remove-TmcRule
   }
   if ($adapter -and $adapter.ConnectionSpecificSuffix -eq $ns.Substring(1)) {
     Set-DnsClient -InterfaceIndex $adapter.InterfaceIndex -ResetConnectionSpecificSuffix
   }
 }
 `
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(sys, `WindowsPowerShell\v1.0\powershell.exe`), "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.Env = append(os.Environ(), "TMC_ADAPTER=TMC-"+id[:12], "TMC_SUFFIX="+suffix, "TMC_IP="+resolverIP, "TMC_CONNECT="+strconv.FormatBool(connect), "TMC_RULE="+strconv.FormatBool(changeRule))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if cmd.Run() != nil {
		return errDNSPolicy
	}
	return nil
}
