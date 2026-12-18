package catalogmappingbootstrap

import (
	"errors"

	"github.com/dujiao-next/internal/constants"
	productcontract "github.com/dujiao-next/internal/modules/catalog/product/contract"

	categorycontract "github.com/dujiao-next/internal/modules/catalog/category/contract"

	mappingapp "github.com/dujiao-next/internal/modules/catalog/mapping/application"
	mappingcontract "github.com/dujiao-next/internal/modules/catalog/mapping/contract"
	notificationcontract "github.com/dujiao-next/internal/modules/notification/contract"
	siteconnectionapp "github.com/dujiao-next/internal/modules/siteconnection/application"
	"github.com/dujiao-next/internal/shared/jsonmap"

	"gorm.io/gorm"
)

// ProductStore 是映射服务装配所需的商品持久化与事务能力。
type ProductStore interface {
	productcontract.Repository
	Transaction(fn func(tx *gorm.DB) error) error
	BindTx(tx *gorm.DB) productcontract.Repository
}

// SKUStore 是映射服务装配所需的 SKU 持久化与事务绑定能力。
type SKUStore interface {
	productcontract.SKURepository
	BindTx(tx *gorm.DB) productcontract.SKURepository
}

// MappingStore 是映射持久化与事务绑定能力。
type MappingStore interface {
	mappingcontract.MappingRepository
	BindTx(tx *gorm.DB) mappingcontract.MappingRepository
}

// SKUMappingStore 是 SKU 映射持久化与事务绑定能力。
type SKUMappingStore interface {
	mappingcontract.SKUMappingRepository
	BindTx(tx *gorm.DB) mappingcontract.SKUMappingRepository
}

// Dependencies 集中声明 Catalog Mapping 模块的启动装配依赖。
type Dependencies struct {
	Mappings    MappingStore
	SKUMappings SKUMappingStore
	Products    ProductStore
	SKUs        SKUStore
	Categories  categorycontract.Repository
	Connections *siteconnectionapp.Service
	Media       mappingcontract.MediaRecorder
	Notifier    notificationcontract.NotificationEnqueuer
}

type changeNotifierAdapter struct {
	enqueuer notificationcontract.NotificationEnqueuer
}

func (a changeNotifierAdapter) NotifyUpstreamProductChange(input mappingcontract.UpstreamChangeNotification) error {
	if a.enqueuer == nil {
		return nil
	}
	return a.enqueuer.Enqueue(notificationcontract.EnqueueInput{
		EventType: constants.NotificationEventUpstreamProductChange,
		BizType:   "product_mapping",
		BizID:     input.MappingID,
		Data: jsonmap.JSON{
			"connection_name":     input.ConnectionName,
			"category_name":       input.CategoryName,
			"local_product_id":    input.LocalProductID,
			"upstream_product_id": input.UpstreamProductID,
			"product_title":       input.ProductTitle,
			"change_type":         input.ChangeType,
			"change_type_label":   input.ChangeTypeLabel,
			"changes_summary":     input.ChangesSummary,
		},
	})
}

// New 创建可直接注入调用方的 Catalog Mapping 应用服务。
func New(dependencies Dependencies) (*mappingapp.Service, error) {
	var changeLogs mappingcontract.UpstreamChangeLogRepository
	if repo, ok := dependencies.Mappings.(mappingcontract.UpstreamChangeLogRepository); ok {
		changeLogs = repo
	}
	var notifier mappingcontract.ChangeNotifier
	if dependencies.Notifier != nil {
		notifier = changeNotifierAdapter{enqueuer: dependencies.Notifier}
	}
	core, err := mappingapp.NewService(mappingapp.Options{
		Mappings:     dependencies.Mappings,
		SKUMappings:  dependencies.SKUMappings,
		Products:     dependencies.Products,
		SKUs:         dependencies.SKUs,
		Categories:   dependencies.Categories,
		Connections:  dependencies.Connections,
		Media:        dependencies.Media,
		Transactions: newUnitOfWork(dependencies.Products, dependencies.SKUs, dependencies.Mappings, dependencies.SKUMappings),
		ChangeLogs:   changeLogs,
		Notifier:     notifier,
	})
	if err != nil {
		return nil, err
	}
	return core, nil
}

// unitOfWork 把商品与映射写入端口绑定到同一数据库事务。
type unitOfWork struct {
	products    ProductStore
	skus        SKUStore
	mappings    MappingStore
	skuMappings SKUMappingStore
}

func newUnitOfWork(
	products ProductStore,
	skus SKUStore,
	mappings MappingStore,
	skuMappings SKUMappingStore,
) mappingcontract.UnitOfWork {
	return &unitOfWork{
		products:    products,
		skus:        skus,
		mappings:    mappings,
		skuMappings: skuMappings,
	}
}

func (unit *unitOfWork) WithinTransaction(fn func(mappingcontract.ImportRepositories) error) error {
	if fn == nil {
		return nil
	}
	if unit == nil || unit.products == nil {
		return errors.New("product transaction repository is nil")
	}
	return unit.products.Transaction(func(tx *gorm.DB) error {
		var skus mappingcontract.ImportTxSKURepository
		if unit.skus != nil {
			skus = unit.skus.BindTx(tx)
		}
		var mappings mappingcontract.ImportTxMappingRepository
		if unit.mappings != nil {
			mappings = unit.mappings.BindTx(tx)
		}
		var skuMappings mappingcontract.ImportTxSKUMappingRepository
		if unit.skuMappings != nil {
			skuMappings = unit.skuMappings.BindTx(tx)
		}
		return fn(mappingcontract.ImportRepositories{
			Products:    unit.products.BindTx(tx),
			SKUs:        skus,
			Mappings:    mappings,
			SKUMappings: skuMappings,
		})
	})
}
