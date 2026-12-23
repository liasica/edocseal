// Copyright (C) edocseal. 2024-present.
//
// Created at 2024-04-08, by liasica

package biz

import (
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	jsoniter "github.com/json-iterator/go"
	"github.com/signintech/gopdf"
	"go.uber.org/zap"

	"auroraride.com/edocseal"
	"auroraride.com/edocseal/internal/ent"
	"auroraride.com/edocseal/internal/ent/document"
	"auroraride.com/edocseal/internal/g"
	"auroraride.com/edocseal/internal/model"
	"auroraride.com/edocseal/pb"
)

// AddAttachmentTitle 添加附件标题
func AddAttachmentTitle(pdf *gopdf.GoPdf, title string) (err error) {
	rect := edocseal.GetPageTitleRect(gopdf.PageSizeA4, edocseal.DefaultTitleFontSize)

	// 设置字体
	err = pdf.SetFontSize(22)
	if err != nil {
		zap.L().Error("AddAttachmentTitle: 字体设置失败", zap.Error(err))
		return
	}

	// 插入标题
	pdf.SetXY(rect.X, rect.Y)
	err = pdf.CellWithOption(
		&gopdf.Rect{W: rect.W, H: rect.H},
		fmt.Sprintf("附件：《%s》", title),
		gopdf.CellOption{Align: gopdf.Center | gopdf.Middle},
	)
	if err != nil {
		zap.L().Error("AddAttachmentTitle: 标题添加失败", zap.Error(err), zap.String("title", title))
		return
	}

	// 还原默认字体大小
	err = pdf.SetFontSize(edocseal.DefaultFontSize)
	if err != nil {
		zap.L().Error("AddAttachmentTitle: 恢复默认字体大小失败", zap.Error(err))
		return
	}
	return
}

// AddTableAttachments 添加表格附件
func AddTableAttachments(pdf *gopdf.GoPdf, attachments []*pb.TableAttachment) (err error) {
	rect := edocseal.GetPageWithoutTitleRect(gopdf.PageSizeA4, edocseal.DefaultTitleFontSize, edocseal.DefaultTitleMargin)

	for _, a := range attachments {
		// 添加页面
		pdf.AddPage()

		err = AddAttachmentTitle(pdf, a.Title)
		if err != nil {
			return
		}

		table := pdf.NewTableLayout(rect.X, rect.Y, edocseal.DefaultTableRowHeight, len(a.Rows))
		w := 0.0
		// 添加并配置表格列
		for _, col := range a.Columns {
			w += col.Scale
			if w > 1 {
				zap.L().Error("AddTableAttachments: 表格列宽度溢出", zap.String("title", a.Title), zap.Float64("width", w))
				return errors.New("表格宽度溢出")
			}
			align := pb.TextAlign_TEXT_ALIGN_CENTER
			if col.Align != nil {
				align = *col.Align
			}
			table.AddColumn(col.Header, col.Scale*rect.W, align.String())
		}

		// 添加表格行
		for _, row := range a.Rows {
			table.AddRow(row.Cells)
		}

		// 设置表格头样式
		table.SetHeaderStyle(gopdf.CellStyle{
			BorderStyle: gopdf.BorderStyle{
				Top:      true,
				Left:     true,
				Bottom:   true,
				Right:    true,
				Width:    2.0,
				RGBColor: gopdf.RGBColor{R: 166, G: 166, B: 166},
			},
			FillColor: gopdf.RGBColor{R: 220, G: 220, B: 220},
			TextColor: gopdf.RGBColor{R: 0, G: 0, B: 0},
			FontSize:  12,
		})

		// 设置表格样式
		table.SetTableStyle(gopdf.CellStyle{
			BorderStyle: gopdf.BorderStyle{
				Top:      true,
				Left:     true,
				Bottom:   true,
				Right:    true,
				Width:    1.0,
				RGBColor: gopdf.RGBColor{R: 166, G: 166, B: 166},
			},
			FillColor: gopdf.RGBColor{R: 255, G: 255, B: 255},
			TextColor: gopdf.RGBColor{R: 0, G: 0, B: 0},
			FontSize:  10,
		})

		// 绘制表格
		err = table.DrawTable()
		if err != nil {
			zap.L().Error("AddTableAttachments: 绘制表格失败", zap.Error(err), zap.String("title", a.Title))
			return err
		}
	}

	return
}

// AddImageAttachments 添加图片附件
// TODO: 单页面多张图
func AddImageAttachments(pdf *gopdf.GoPdf, attachments []*pb.ImageAttachment, align int) (err error) {
	size := gopdf.PageSizeA4

	iap := filepath.Join(g.GetRuntimeDir(), uuid.NewString())
	_ = os.MkdirAll(iap, os.ModePerm)
	defer func(name string) {
		_ = os.Remove(name)
	}(iap)

	rect := edocseal.GetPageWithoutTitleRect(size, edocseal.DefaultTitleFontSize, edocseal.DefaultTitleMargin)

	for _, a := range attachments {
		pdf.AddPage()

		// 插入标题
		err = AddAttachmentTitle(pdf, a.Title)
		if err != nil {
			return
		}

		// TODO: 附件多张照片
		for _, imageUrl := range a.Url {
			if !strings.HasPrefix(imageUrl, "http") {
				imageUrl = "https://cdn.auroraride.com/" + imageUrl
			}

			var imagePath string
			_, imagePath, err = edocseal.DownloadFile(imageUrl, iap)
			if err != nil {
				zap.L().Error("AddImageAttachments: 下载图片失败", zap.Error(err), zap.String("url", imageUrl))
				return
			}

			// 获取图片大小
			var iw, ih int
			iw, ih, err = edocseal.GetImageSize(imagePath)
			if err != nil {
				zap.L().Error("AddImageAttachments: 获取图片大小失败", zap.Error(err), zap.String("imagePath", imagePath), zap.String("url", imageUrl))
				return
			}

			r := &gopdf.Rect{}
			r.W, r.H = edocseal.ScaleRect(float64(iw), float64(ih), rect.W, rect.H)

			x, y := rect.X, rect.Y
			// 水平居中
			if align&gopdf.Center == gopdf.Center {
				x = rect.X + (rect.W-r.W)/2
			}
			// 垂直居中
			if align&gopdf.Middle == gopdf.Middle {
				y = rect.Y + (rect.H-r.H)/2
			}

			// 添加图片
			err = pdf.Image(imagePath, x, y, r)
			if err != nil {
				zap.L().Error("AddImageAttachments: 添加图片失败", zap.Error(err), zap.String("imagePath", imagePath), zap.String("url", imageUrl))
				return
			}

			break
		}
	}

	return
}

// FillForm 填充 PDF 表单并返回排版后仍然超宽的字段及其实际宽度
func FillForm(pdf *gopdf.GoPdf, fields map[string]model.TemplateField, values map[string]*pb.ContractFormField) (overflow map[string]float64, err error) {
	size := gopdf.PageSizeA4
	overflow = make(map[string]float64)

	// 填充字段
	for k, v := range values {
		c, ok := fields[k]
		if !ok {
			zap.L().Warn("字段不存在", zap.String("field", k))
			continue
		}

		// 设置页面
		err = pdf.SetPage(c.Page)
		if err != nil {
			zap.L().Info("填充字段 - 页面设置失败", zap.Error(err))
			return
		}

		rect := c.Rectangle
		switch val := v.Value.(type) {
		case *pb.ContractFormField_Text:
			var width float64
			width, err = fillFormText(
				pdf,
				k,
				rect,
				val.Text,
			)
			if width > rect.Width() {
				overflow[k] = width
			}
		case *pb.ContractFormField_Checkbox:
			x := rect.LeftBottom.X
			y := size.H - rect.RightTop.Y
			err = pdf.ImageFrom(g.GetCheckImage(), x, y, &gopdf.Rect{W: rect.Width(), H: rect.Height()})
		}
		if err != nil {
			zap.L().Info("表单填充失败", zap.Error(err))
			return
		}
	}
	return
}

// fillFormText 按控件宽度排版户籍地址和紧急联系人，其他字段保持默认字号
func fillFormText(
	pdf *gopdf.GoPdf,
	key string,
	rect *model.TemplateRectangle,
	text string,
) (width float64, err error) {
	const minSize = 6.0
	width, err = pdf.MeasureTextWidth(text)
	if err != nil {
		return
	}
	lines := []string{text}
	if (key == "address" || key == "riderContact") && width > rect.Width() && rect.Width() > 0 {
		fontSize := edocseal.DefaultFontSize * rect.Width() / width
		// 单行放不下时按两行排版，每行留出 1 磅间距
		if fontSize < minSize && rect.Height() >= 2*(minSize+1) {
			lines, width, err = splitFormText(
				pdf,
				text,
				width,
				edocseal.DefaultFontSize*rect.Width()/minSize,
			)
			if err != nil {
				return
			}
			fontSize = min(rect.Height()/2-1, edocseal.DefaultFontSize*rect.Width()/width)
		}

		// 字号向下取到 0.1 磅，避免四舍五入后越过控件右边界
		fontSize = max(minSize, min(edocseal.DefaultFontSize, math.Floor(fontSize*10)/10))
		err = pdf.SetFontSize(fontSize)
		if err != nil {
			return
		}
		defer func() {
			if resetErr := pdf.SetFontSize(edocseal.DefaultFontSize); err == nil {
				err = resetErr
			}
		}()
		width = width * fontSize / edocseal.DefaultFontSize
	}

	lineHeight := rect.Height() / float64(len(lines))
	for i, line := range lines {
		pdf.SetXY(rect.LeftBottom.X, gopdf.PageSizeA4.H-rect.RightTop.Y+float64(i)*lineHeight)
		err = pdf.CellWithOption(&gopdf.Rect{W: rect.Width(), H: lineHeight}, line, gopdf.CellOption{Align: gopdf.Left | gopdf.Middle})
		if err != nil {
			return
		}
	}
	return
}

// splitFormText 优先在联系电话前分行，否则按字宽平分，不截断中文字符
func splitFormText(
	pdf *gopdf.GoPdf,
	text string,
	width float64,
	limit float64,
) (lines []string, widest float64, err error) {
	var prefix float64
	if index := strings.LastIndex(text, " - "); index > 0 {
		cut := index + len(" - ")
		prefix, err = pdf.MeasureTextWidth(text[:cut])
		if err != nil {
			return
		}
		widest = max(prefix, width-prefix)
		if widest <= limit {
			lines = []string{text[:cut], text[cut:]}
			return
		}
	}

	prefix = 0
	for index, char := range text {
		var advance float64
		advance, err = pdf.MeasureTextWidth(string(char))
		if err != nil {
			return
		}
		if index > 0 && 2*prefix+advance > width {
			lines = []string{text[:index], text[index:]}
			widest = max(prefix, width-prefix)
			return
		}
		prefix += advance
	}
	lines = []string{text}
	widest = width
	return
}

// CreateDocument 根据模板创建待签约文档
func CreateDocument(req *pb.ContractServiceCreateRequest, upload bool) (doc *ent.Document, err error) {
	expire := time.Unix(req.Expire, 0)

	// 查询文档防止重复创建
	jc := jsoniter.Config{SortMapKeys: true}.Froze()
	reqBytes, _ := jc.Marshal(req.Values)
	hasher := md5.New()
	// 写入模板ID
	hasher.Write([]byte(req.TemplateId))
	// 写入身份证号
	hasher.Write([]byte(req.Idcard))
	// 写入过期时间
	hasher.Write([]byte(strconv.FormatInt(req.Expire, 10)))
	// 写入字段
	hasher.Write(reqBytes)
	hash := hex.EncodeToString(hasher.Sum(nil))

	// 查找是否已存在未失效的未签约合同
	doc, _ = ent.NewDatabase().Document.Query().
		Where(
			document.Hash(hash),
			document.IDCardNumber(req.Idcard),
			document.StatusIn(document.StatusUnsigned),
			document.ExpiresAtGTE(expire),
		).
		First(context.Background())
	if doc != nil {
		return
	}

	// 获取模板和配置
	var tmpl *model.Template
	tmpl, err = GetTemplate(req.TemplateId)
	if err != nil {
		return
	}

	// 生成文档ID
	docId := time.Now().Format("20060102") + g.GetID()

	paths := NewPaths(docId)

	// 创建文件夹
	err = edocseal.CreateDirectory(filepath.Dir(paths.UnSigned))
	if err != nil {
		return
	}

	simfang, font := g.GetFontSimFang()
	creator := edocseal.NewPdfCreator(
		edocseal.WithFont(simfang, font),
		edocseal.WithDefaultFont(simfang, "", edocseal.DefaultFontSize),
	)

	// 创建PDF
	var b []byte
	b, err = creator.CreatePDF(paths.UnSigned, tmpl.Content(), func(pdf *gopdf.GoPdf) error {
		_, err = FillForm(pdf, tmpl.Fields, req.Values)
		if err != nil {
			return err
		}
		// 添加表格附件
		if len(req.TableAttachment) > 0 {
			err = AddTableAttachments(pdf, req.TableAttachment)
			if err != nil {
				return err
			}
		}
		// 添加图片附件
		if len(req.ImageAttachments) > 0 {
			return AddImageAttachments(pdf, req.ImageAttachments, gopdf.Center)
		}
		return nil
	})
	if err != nil {
		zap.L().Info("创建PDF失败", zap.Error(err))
		return
	}

	// 上传合同
	var url string
	if upload {
		url, err = UploadDocument(paths.OssUnSigned, b)
		if err != nil {
			return
		}
	}

	// 保存文档信息
	doc, err = ent.NewDatabase().Document.Create().
		SetID(docId).
		SetHash(hash).
		SetTemplateID(req.TemplateId).
		SetIDCardNumber(req.Idcard).
		SetStatus(document.StatusUnsigned).
		SetPaths(paths).
		SetExpiresAt(expire).
		SetUnsignedURL(url).
		SetCreateAt(time.Now()).
		Save(context.Background())

	return
}

// SignDocument 文档签约
func SignDocument(req *pb.ContractServiceSignRequest, upload bool) (url string, err error) {
	doc, _ := QueryDocument(req.DocId)
	if doc == nil {
		return "", errors.New("未找到待签约文档")
	}

	if doc.Status == document.StatusSigned {
		url = doc.SignedURL
		return
	}

	// 获取当前签约企业
	var ep *ent.Enterprise
	ep, err = QueryEnterprise("")
	if err != nil {
		return
	}

	var img []byte
	img, err = signWithEnterprise(doc, req, ep, ResolveCertificateIssuer(req.CertificateIssuer))
	if err != nil {
		return
	}

	// 上传至阿里云
	if upload {
		// 读取合同
		var b []byte
		b, err = os.ReadFile(doc.Paths.Signed)
		if err != nil {
			return
		}

		// 上传合同
		url, err = UploadDocument(doc.Paths.OssSigned, b)
		if err != nil {
			return
		}

		// 上传签名图片
		ao, _ := oss()
		_ = ao.UploadBytes(doc.Paths.OssImage, img)
	}

	zap.L().Info("签名成功", zap.String("docId", req.DocId), zap.String("url", url))

	// 更新数据库
	err = doc.Update().SetStatus(document.StatusSigned).SetSignedURL(url).Exec(context.Background())
	if err != nil {
		zap.L().Error("更新文档状态失败 → 签约成功", zap.Error(err), zap.String("docId", req.DocId), zap.String("url", url))
	}
	return
}

// signWithEnterprise 以指定签约企业与签署人签署未签约文档，返回签署人签名图片
// 企业证书按 enterpriseIssuer 选取，个人证书按请求中的证书生成方式签发
func signWithEnterprise(
	doc *ent.Document,
	req *pb.ContractServiceSignRequest,
	ep *ent.Enterprise,
	enterpriseIssuer string,
) (img []byte, err error) {
	// 获取模板
	var tmpl *model.Template
	tmpl, err = GetTemplate(doc.TemplateID)
	if err != nil {
		return
	}

	// 获取未签名文档
	if !edocseal.FileExists(doc.Paths.UnSigned) {
		err = errors.New("未找到未签约文档")
		return
	}

	// 保存签名
	img, err = base64.StdEncoding.DecodeString(req.Image)
	if err != nil {
		return
	}
	err = os.WriteFile(doc.Paths.Image, img, os.ModePerm)
	if err != nil {
		return
	}

	issuer := ResolveCertificateIssuer(req.CertificateIssuer)

	// 获取企业证书与签章
	var ec *ent.EnterpriseCertification
	ec, err = EnterpriseCertificate(ep, enterpriseIssuer)
	if err != nil {
		return
	}

	var sealPath string
	sealPath, err = EnterpriseSealPath(ep.CreditCode)
	if err != nil {
		return
	}

	// 获取个人证书
	var cert *ent.Certification
	cert, err = RequestCertificae(issuer, ep, req.Name, req.Province, req.City, req.Address, req.Phone, req.Idcard)
	if err != nil {
		return
	}

	// 保存配置
	cfgPath, _ := filepath.Abs(filepath.Join(filepath.Dir(doc.Paths.UnSigned), "config.json"))
	kp, _ := filepath.Abs(cert.PrivatePath)
	cp, _ := filepath.Abs(cert.CertPath)

	signed, _ := filepath.Abs(doc.Paths.Signed)
	unsigned, _ := filepath.Abs(doc.Paths.UnSigned)
	imgPath, _ := filepath.Abs(doc.Paths.Image)

	eSeal, _ := filepath.Abs(sealPath)
	eKey, _ := filepath.Abs(ec.PrivatePath)
	eCert, _ := filepath.Abs(ec.CertPath)

	sb, _ := jsoniter.Marshal(&model.Sign{
		TemplateID: doc.TemplateID,
		InFile:     unsigned,
		OutFile:    signed,
		Signatures: []model.Signature{
			{
				Field: model.EntSignField,
				Image: eSeal,
				Key:   eKey,
				Cert:  eCert,
				Rect:  tmpl.Fields[model.EntSignField].Rectangle.IntList(),
				Page:  tmpl.Fields[model.EntSignField].Page - 1,
			},
			{
				Field: model.PersonalSignField,
				Image: imgPath,
				Key:   kp,
				Cert:  cp,
				Rect:  tmpl.Fields[model.PersonalSignField].Rectangle.IntList(),
				Page:  tmpl.Fields[model.PersonalSignField].Page - 1,
			},
		},
	})
	err = os.WriteFile(cfgPath, sb, os.ModePerm)
	if err != nil {
		zap.L().Error("文档写入失败", zap.Error(err), zap.Reflect("payload", req), zap.Error(err))
		return
	}

	// 调用签名
	var out []byte
	out, err = edocseal.Exec(g.GetSigner(), "--config", cfgPath)
	if err != nil {
		zap.L().Error("签名失败", zap.Error(err), zap.Reflect("payload", req), zap.String("output", string(out)))
	}
	return
}

// UploadDocument 上传至阿里云
func UploadDocument(path string, b []byte) (url string, err error) {
	// 获取OSS配置
	var (
		ao *edocseal.AliyunOss
	)
	ao, err = oss()
	if err != nil {
		return
	}

	// 上传至oss
	err = ao.UploadBytes(path, b)
	if err != nil {
		return
	}

	return CreateShortUrl(g.GetAliyunOss().GetUrl(path))
}
