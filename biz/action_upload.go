package biz

import (
	"io"
	"net"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/jlaffaye/ftp"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// UploadFileAction 遍历 df.Action，处理 upload_sftp / upload_ftp 上传动作。
// value 格式：host:port:username:password:local_file:remote_path，各字段支持 {变量} 占位符。
func (df DataFile) UploadFileAction(lang string, depOutVars map[string][]interface{}) (err error) {
	if len(df.Action) == 0 {
		return
	}

	for _, item := range df.Action {
		protocol := ""
		switch item.Type {
		case "upload_sftp":
			protocol = "sftp"
		case "upload_ftp":
			protocol = "ftp"
		default:
			continue
		}

		parts := strings.Split(Interface2Str(item.Value), ":")
		if len(parts) < 6 {
			err = E("error.upload_value_invalid")
			Logger.Error("%s", err)
			return
		}

		host := resolveUploadField(lang, parts[0], depOutVars)
		port := resolveUploadField(lang, parts[1], depOutVars)
		username := resolveUploadField(lang, parts[2], depOutVars)
		password := resolveUploadField(lang, parts[3], depOutVars)
		localFile := resolveUploadField(lang, parts[4], depOutVars)
		remotePath := resolveUploadField(lang, parts[5], depOutVars)

		if len(host) == 0 || len(username) == 0 || len(password) == 0 || len(localFile) == 0 || len(remotePath) == 0 {
			err = E("error.upload_value_invalid")
			Logger.Error("%s", err)
			return
		}

		if len(port) == 0 {
			if protocol == "sftp" {
				port = "22"
			} else {
				port = "21"
			}
		}

		localPath, errTmp := resolveLocalFilePath(localFile)
		if errTmp != nil {
			err = errTmp
			Logger.Error("%s", err)
			return
		}

		// remote_path 始终视为远端目录，自动拼上本地文件名
		remotePath = path.Join(remotePath, filepath.Base(localFile))

		if protocol == "sftp" {
			err = uploadBySftp(host, port, username, password, localPath, remotePath)
		} else {
			err = uploadByFtp(host, port, username, password, localPath, remotePath)
		}
		if err != nil {
			Logger.Error("%s", err)
			return
		}
	}

	return
}

// resolveUploadField 解析字段中的 {变量} 占位符（来自 depOutVars/系统参数）及内置函数占位符。
func resolveUploadField(lang, raw string, depOutVars map[string][]interface{}) string {
	if len(raw) == 0 {
		return raw
	}
	resolved, _, _, err := GetIndexStr(lang, raw, "", "", depOutVars)
	if err != nil {
		Logger.Warning("%s", err)
	}
	return resolved
}

// resolveLocalFilePath 定位待上传的本地文件：绝对路径直接使用，相对路径依次在 download/upload 目录下查找。
func resolveLocalFilePath(localFile string) (localPath string, err error) {
	if filepath.IsAbs(localFile) {
		if _, errTmp := os.Stat(localFile); errTmp != nil {
			err = E("error.upload_local_file_not_found", localFile)
			return
		}
		return localFile, nil
	}
	for _, base := range []string{DownloadBasePath, UploadBasePath} {
		p := filepath.Join(base, localFile)
		if _, errTmp := os.Stat(p); errTmp == nil {
			return p, nil
		}
	}
	err = E("error.upload_local_file_not_found", localFile)
	return
}

// uploadBySftp 通过 SFTP（SSH 账号密码）上传本地文件到远端路径。
func uploadBySftp(host, port, username, password, localPath, remotePath string) (err error) {
	sshConfig := &ssh.ClientConfig{
		User:            username,
		Auth:            []ssh.AuthMethod{ssh.Password(password)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), // 测试平台，容忍主机密钥
		Timeout:         10 * time.Second,
	}

	conn, errTmp := ssh.Dial("tcp", net.JoinHostPort(host, port), sshConfig)
	if errTmp != nil {
		err = E("error.upload_connect_failed", host)
		Logger.Error("%s: %s", err, errTmp)
		return
	}
	defer conn.Close()

	client, errTmp := sftp.NewClient(conn)
	if errTmp != nil {
		err = E("error.upload_connect_failed", host)
		Logger.Error("%s: %s", err, errTmp)
		return
	}
	defer client.Close()

	// SFTP 的 Create 不会自动创建父目录，先确保远端目录存在（不存在则递归创建）
	if dir := path.Dir(remotePath); dir != "." && dir != "/" && dir != "" {
		if errTmp = client.MkdirAll(dir); errTmp != nil {
			err = E("error.upload_failed", host, remotePath)
			Logger.Error("%s: %s", err, errTmp)
			return
		}
	}

	src, errTmp := os.Open(localPath)
	if errTmp != nil {
		err = E("error.upload_local_file_not_found", localPath)
		Logger.Error("%s: %s", err, errTmp)
		return
	}
	defer src.Close()

	dst, errTmp := client.Create(remotePath)
	if errTmp != nil {
		err = E("error.upload_failed", host, remotePath)
		Logger.Error("%s: %s", err, errTmp)
		return
	}
	defer dst.Close()

	if _, errTmp = io.Copy(dst, src); errTmp != nil {
		err = E("error.upload_failed", host, remotePath)
		Logger.Error("%s: %s", err, errTmp)
		return
	}

	Logger.Info("上传文件成功 host:%s remote:%s", host, remotePath)
	return
}

// uploadByFtp 通过 FTP（账号密码）上传本地文件到远端路径。
func uploadByFtp(host, port, username, password, localPath, remotePath string) (err error) {
	conn, errTmp := ftp.Dial(net.JoinHostPort(host, port), ftp.DialWithTimeout(10*time.Second))
	if errTmp != nil {
		err = E("error.upload_connect_failed", host)
		Logger.Error("%s: %s", err, errTmp)
		return
	}
	defer conn.Quit()

	if errTmp = conn.Login(username, password); errTmp != nil {
		err = E("error.upload_connect_failed", host)
		Logger.Error("%s: %s", err, errTmp)
		return
	}

	// FTP 不会自动创建目录，先确保远端目录存在（不存在则递归创建）
	if errTmp = ftpMakeDirs(conn, path.Dir(remotePath)); errTmp != nil {
		err = E("error.upload_failed", host, remotePath)
		Logger.Error("%s: %s", err, errTmp)
		return
	}

	src, errTmp := os.Open(localPath)
	if errTmp != nil {
		err = E("error.upload_local_file_not_found", localPath)
		Logger.Error("%s: %s", err, errTmp)
		return
	}
	defer src.Close()

	if errTmp = conn.Stor(remotePath, src); errTmp != nil {
		err = E("error.upload_failed", host, remotePath)
		Logger.Error("%s: %s", err, errTmp)
		return
	}

	Logger.Info("上传文件成功 host:%s remote:%s", host, remotePath)
	return
}

// ftpMakeDirs 在 FTP 服务器上递归创建目录，目录已存在视为成功。
func ftpMakeDirs(conn *ftp.ServerConn, dir string) error {
	dir = path.Clean(dir)
	if dir == "" || dir == "." || dir == "/" {
		return nil
	}
	if err := conn.MakeDir(dir); err == nil {
		return nil
	}
	// 直接创建失败（可能父目录不存在或目录已存在）：先确保父目录存在再重试
	if parent := path.Dir(dir); parent != dir {
		if err := ftpMakeDirs(conn, parent); err != nil {
			return err
		}
	}
	if err := conn.MakeDir(dir); err != nil {
		// 目录已存在视为成功
		if _, listErr := conn.List(dir); listErr == nil {
			return nil
		}
		return err
	}
	return nil
}
