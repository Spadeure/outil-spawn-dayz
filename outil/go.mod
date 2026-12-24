module lunarkadeloot

go 1.26.0

require (
	github.com/kr/fs v0.1.0
	github.com/pkg/sftp v0.0.0
	golang.org/x/crypto v0.54.0
	golang.org/x/sys v0.51.0
	golang.org/x/term v0.49.0
)

replace github.com/pkg/sftp => ../libs/sftp

replace golang.org/x/crypto => ../libs/crypto

replace golang.org/x/sys => ../libs/sys

replace golang.org/x/term => ../libs/term

replace github.com/kr/fs => ../libs/fs
