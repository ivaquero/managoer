// Package upload 提供田间图片上传与本地文件存储：客户端压缩后以 multipart 上传，
// 服务端校验类型与大小、按 SHA-256 去重、登记 upload_files 元数据，并通过 /uploads/<path> 静态访问。
package upload

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"farm-platform/internal/platform"
	"farm-platform/pkg/dto"
	"farm-platform/pkg/errs"
)

// MaxImageBytes 是单张图片的服务端大小上限（客户端会先压缩到 300–500KB）。
const MaxImageBytes = 5 << 20

var extByMime = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
	"image/gif":  ".gif",
}

// Service 负责图片落盘与元数据登记。
type Service struct {
	DB       *gorm.DB
	Dir      string
	MaxBytes int64
}

func New(db *gorm.DB, dir string) *Service {
	if strings.TrimSpace(dir) == "" {
		dir = "./uploads"
	}
	return &Service{DB: db, Dir: dir, MaxBytes: MaxImageBytes}
}

func tooLarge() error {
	return errs.New(errs.CodeBadRequest, http.StatusRequestEntityTooLarge, "图片大小不能超过 5 MB")
}

func (s *Service) filePath(url string) string {
	rel := strings.TrimPrefix(url, "/uploads/")
	return filepath.Join(s.Dir, filepath.FromSlash(rel))
}

func safeName(name, ext string) string {
	name = strings.TrimSpace(filepath.Base(strings.ReplaceAll(name, "\\", "/")))
	name = strings.TrimSpace(strings.Trim(name, "."))
	if name == "" || name == "/" {
		name = "photo" + ext
	}
	r := []rune(name)
	if len(r) > 80 {
		name = string(r[len(r)-80:])
	}
	return name
}

func randHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

// Save 校验并保存图片字节，返回可访问 URL 与元数据；相同内容（SHA-256 一致且文件仍在）复用已有地址。
func (s *Service) Save(name string, data []byte, actorID int64) (dto.UploadResult, error) {
	if len(data) == 0 {
		return dto.UploadResult{}, errs.BadRequest("图片内容为空")
	}
	if int64(len(data)) > s.MaxBytes {
		return dto.UploadResult{}, tooLarge()
	}
	mime := http.DetectContentType(data)
	ext, ok := extByMime[mime]
	if !ok {
		return dto.UploadResult{}, errs.BadRequest("仅支持 JPG / PNG / WebP / GIF 图片")
	}
	sum := sha256.Sum256(data)
	sha := hex.EncodeToString(sum[:])

	var existing platform.UploadFile
	if err := s.DB.Where("sha256 = ? AND mime = ?", sha, mime).Order("id ASC").First(&existing).Error; err == nil {
		if _, statErr := os.Stat(s.filePath(existing.URL)); statErr == nil {
			return dto.UploadResult{
				URL: existing.URL, Name: existing.Name, Mime: existing.Mime,
				SizeBytes: existing.SizeBytes, SHA256: existing.SHA256,
			}, nil
		}
	}

	now := time.Now()
	relDir := path.Join(now.Format("2006"), now.Format("01"))
	fname := fmt.Sprintf("%s-%s%s", sha[:12], randHex(6), ext)
	dir := filepath.Join(s.Dir, filepath.FromSlash(relDir))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return dto.UploadResult{}, errs.Internal("创建上传目录失败")
	}
	if err := os.WriteFile(filepath.Join(dir, fname), data, 0o644); err != nil {
		return dto.UploadResult{}, errs.Internal("保存图片失败")
	}
	url := "/uploads/" + path.Join(relDir, fname)
	rec := platform.UploadFile{
		URL: url, Name: safeName(name, ext), Mime: mime,
		SizeBytes: int64(len(data)), SHA256: sha, UploadedBy: &actorID,
	}
	if err := s.DB.Create(&rec).Error; err != nil {
		return dto.UploadResult{}, fmt.Errorf("save upload meta: %w", err)
	}
	platform.Audit(s.DB, &actorID, "upload.create", "upload_file", fmt.Sprint(rec.ID),
		map[string]any{"url": url, "mime": mime, "size_bytes": len(data), "sha256": sha})
	return dto.UploadResult{
		URL: url, Name: rec.Name, Mime: mime, SizeBytes: rec.SizeBytes, SHA256: sha,
	}, nil
}

// RegisterRoutes 注册图片上传接口（执行填报、检查登记与整改提交可上传）与 /uploads 静态访问。
func RegisterRoutes(r *gin.Engine, rg *gin.RouterGroup, db *gorm.DB, dir string) {
	svc := New(db, dir)
	rg.POST("/uploads", platform.RequireAnyPerm(platform.PermExecCreate, platform.PermInspectManage, platform.PermRectRectify), func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, svc.MaxBytes+(1<<20))
		fh, err := c.FormFile("file")
		if err != nil {
			var mbe *http.MaxBytesError
			if errors.As(err, &mbe) {
				platform.Fail(c, tooLarge())
				return
			}
			platform.Fail(c, errs.BadRequest("请选择要上传的图片（multipart 字段名 file）"))
			return
		}
		if fh.Size > svc.MaxBytes {
			platform.Fail(c, tooLarge())
			return
		}
		f, err := fh.Open()
		if err != nil {
			platform.Fail(c, errs.BadRequest("读取上传文件失败"))
			return
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, svc.MaxBytes+1))
		if err != nil {
			platform.Fail(c, errs.BadRequest("读取上传文件失败"))
			return
		}
		actor, _ := platform.CurrentUser(c)
		res, err := svc.Save(fh.Filename, data, actor.UserID)
		if err != nil {
			platform.Fail(c, err)
			return
		}
		c.JSON(http.StatusCreated, dto.APIResponse{Code: errs.CodeOK, Message: "ok", Data: res})
	})
	r.Static("/uploads", svc.Dir)
}
