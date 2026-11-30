// Command restore decrypts a backup into a target directory for disaster
// recovery or isolated restore testing:
//
//	restore -backup backups/backup-20240101.tar.gz.age -dest restore-test
//
// The passphrase is read from SESSION_SECRET, matching backup encryption.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/backup"
)

func main() {
	backupPath := flag.String("backup", "", "path to the encrypted backup file")
	dest := flag.String("dest", "", "directory to restore into")
	flag.Parse()
	if *backupPath == "" || *dest == "" {
		fmt.Fprintln(os.Stderr, "usage: restore -backup <file> -dest <dir>")
		os.Exit(2)
	}
	passphrase := os.Getenv("SESSION_SECRET")
	if len(passphrase) < 32 {
		fmt.Fprintln(os.Stderr, "SESSION_SECRET must be at least 32 characters — it is the backup encryption passphrase")
		os.Exit(1)
	}
	if err := runRestore(*backupPath, *dest, passphrase); err != nil {
		fmt.Fprintln(os.Stderr, "restore failed:", err)
		os.Exit(1)
	}
	fmt.Println("restored into", *dest)
}

func runRestore(backupPath, dest, passphrase string) error {
	return backup.Restore(backupPath, dest, passphrase)
}
