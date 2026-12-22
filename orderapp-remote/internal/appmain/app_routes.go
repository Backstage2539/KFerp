package appmain

import (
	"context"
	authzapp "orderapp/internal/application/authz"
	bomapp "orderapp/internal/application/bom"
	catalogapp "orderapp/internal/application/catalog"
	companyapp "orderapp/internal/application/company"
	contractsapp "orderapp/internal/application/contracts"
	costingapp "orderapp/internal/application/costing"
	customerapp "orderapp/internal/application/customer"
	customerfulfillmentapp "orderapp/internal/application/customerfulfillment"
	customerportalapp "orderapp/internal/application/customerportal"
	financeapp "orderapp/internal/application/finance"
	inventoryapp "orderapp/internal/application/inventory"
	manufacturingapp "orderapp/internal/application/manufacturing"
	materialsapp "orderapp/internal/application/materials"
	messagecenterapp "orderapp/internal/application/messagecenter"
	productcreatorapp "orderapp/internal/application/productcreator"
	productionapp "orderapp/internal/application/production"
	productspecmigrationapp "orderapp/internal/application/productspecmigration"
	purchaseapp "orderapp/internal/application/purchase"
	salesapp "orderapp/internal/application/sales"
	samplesapp "orderapp/internal/application/samples"
	stockapp "orderapp/internal/application/stock"
	docconvert "orderapp/internal/infrastructure/docconvert"
	postgresauthz "orderapp/internal/infrastructure/postgres/authz"
	postgresbom "orderapp/internal/infrastructure/postgres/bom"
	postgrescatalog "orderapp/internal/infrastructure/postgres/catalog"
	postgrescompany "orderapp/internal/infrastructure/postgres/company"
	postgrescontracts "orderapp/internal/infrastructure/postgres/contracts"
	postgrescosting "orderapp/internal/infrastructure/postgres/costing"
	postgrescustomer "orderapp/internal/infrastructure/postgres/customer"
	postgrescustomerfulfillment "orderapp/internal/infrastructure/postgres/customerfulfillment"
	postgrescustomerportal "orderapp/internal/infrastructure/postgres/customerportal"
	postgresfinance "orderapp/internal/infrastructure/postgres/finance"
	greenpg "orderapp/internal/infrastructure/postgres/greenbatch"
	postgresinventory "orderapp/internal/infrastructure/postgres/inventory"
	postgresmanufacturing "orderapp/internal/infrastructure/postgres/manufacturing"
	postgresmaterials "orderapp/internal/infrastructure/postgres/materials"
	postgresmessagecenter "orderapp/internal/infrastructure/postgres/messagecenter"
	resolutionpg "orderapp/internal/infrastructure/postgres/orderresolution"
	postgresproductcreator "orderapp/internal/infrastructure/postgres/productcreator"
	postgresproduction "orderapp/internal/infrastructure/postgres/production"
	postgresproductspecmigration "orderapp/internal/infrastructure/postgres/productspecmigration"
	postgrespurchase "orderapp/internal/infrastructure/postgres/purchase"
	postgressales "orderapp/internal/infrastructure/postgres/sales"
	samplespg "orderapp/internal/infrastructure/postgres/samples"
	postgresstock "orderapp/internal/infrastructure/postgres/stock"
	wechataccount "orderapp/internal/infrastructure/wechataccount"
	bomhttp "orderapp/internal/interfaces/http/bom"
	cataloghttp "orderapp/internal/interfaces/http/catalog"
	companyhttp "orderapp/internal/interfaces/http/company"
	contractshttp "orderapp/internal/interfaces/http/contracts"
	costinghttp "orderapp/internal/interfaces/http/costing"
	customerhttp "orderapp/internal/interfaces/http/customer"
	customerfulfillmenthttp "orderapp/internal/interfaces/http/customerfulfillment"
	customerportalhttp "orderapp/internal/interfaces/http/customerportal"
	financehttp "orderapp/internal/interfaces/http/finance"
	freighthttp "orderapp/internal/interfaces/http/freight"
	inventoryhttp "orderapp/internal/interfaces/http/inventory"
	manufacturinghttp "orderapp/internal/interfaces/http/manufacturing"
	materialshttp "orderapp/internal/interfaces/http/materials"
	messagecenterhttp "orderapp/internal/interfaces/http/messagecenter"
	notificationhttp "orderapp/internal/interfaces/http/notifications"
	officialaccounthttp "orderapp/internal/interfaces/http/officialaccount"
	resolutionhttp "orderapp/internal/interfaces/http/orderresolution"
	pageentryhttp "orderapp/internal/interfaces/http/pageentry"
	productcreatorhttp "orderapp/internal/interfaces/http/productcreator"
	productionhttp "orderapp/internal/interfaces/http/production"
	productspecmigrationhttp "orderapp/internal/interfaces/http/productspecmigration"
	purchasehttp "orderapp/internal/interfaces/http/purchase"
	saleshttp "orderapp/internal/interfaces/http/sales"
	sampleshttp "orderapp/internal/interfaces/http/samples"
	stockhttp "orderapp/internal/interfaces/http/stock"
	supporthttp "orderapp/internal/interfaces/http/support"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
)

func registerAppRoutes(e *echo.Echo, pool *pgxpool.Pool, cfg appConfig) func(context.Context) {
	schema := cfg.Schema
	assetDir := cfg.AssetDir
	authzSvc := authzapp.NewService(postgresauthz.NewRepository(pool, schema))
	customerPortalRepo := postgrescustomerportal.NewRepository(pool, schema)
	bomSvc := bomapp.NewService(postgresbom.NewRepository(pool, schema).WithPrivateProcessingBOMRefresh(customerPortalRepo.RefreshPrivateProcessingDefaultBOMTx))
	catalogSvc := catalogapp.NewService(postgrescatalog.NewRepository(pool, schema).WithPrivateProcessingEnrollment(customerPortalRepo.EnablePrivateProcessingProductTx))
	companySvc := companyapp.NewService(postgrescompany.NewRepository(pool, schema))
	contractConverter := contractsapp.PDFConverter(docconvert.NewLibreOfficeConverter(cfg.DocxConverterCommand))
	if cfg.DocxConverterURL != "" {
		contractConverter = docconvert.NewGotenbergConverter(cfg.DocxConverterURL)
	}
	contractsSvc := contractsapp.NewService(postgrescontracts.NewRepository(pool, schema, postgrescontracts.WithAssetDir(assetDir)), contractConverter, contractsapp.WithAssetDir(assetDir))
	costingSvc := costingapp.NewService(postgrescosting.NewRepository(pool, schema))
	customerSvc := customerapp.NewService(postgrescustomer.NewRepository(pool, schema, assetDir))
	customerFulfillmentSvc := customerfulfillmentapp.NewService(postgrescustomerfulfillment.NewRepository(pool, schema))
	customerPortalIdentity := customerPortalIdentityProvider(cfg)
	customerPortalSvc := customerportalapp.NewService(customerPortalRepo, customerPortalIdentity)
	financeSvc := financeapp.NewService(postgresfinance.NewRepository(pool, schema))
	inventorySvc := inventoryapp.NewService(postgresinventory.NewRepository(pool, schema))
	manufacturingSvc := manufacturingapp.NewService(postgresmanufacturing.NewRepository(pool, schema))
	materialsSvc := materialsapp.NewService(postgresmaterials.NewRepository(pool, schema))
	messageCenterSvc := messagecenterapp.NewService(postgresmessagecenter.NewRepository(pool, schema))
	productionSvc := productionapp.NewService(postgresproduction.NewRepository(pool, schema))
	productSpecMigrationSvc := productspecmigrationapp.NewService(postgresproductspecmigration.NewRepository(pool, schema))
	stockSvc := stockapp.NewService(postgresstock.NewRepository(pool, schema))
	purchaseSvc := purchaseapp.NewService(postgrespurchase.NewRepository(pool, schema), stockSvc)
	productCreatorRepo := postgresproductcreator.NewRepository(pool, schema).WithRecipeBOM(bomSvc).WithProcessingPublication(customerPortalRepo.EnableProcessingForCreatorRunTx)
	productCreatorSvc := productcreatorapp.NewService(productCreatorRepo)
	productCreatorExecutor := postgresproductcreator.NewBusinessExecutor(schema, pool, catalogSvc, materialsSvc, bomSvc, purchaseSvc, costingSvc)
	productCreatorSvc.UseConfigurationExecutor(productCreatorExecutor)
	productCreatorSvc.UseRunStepExecutor(productCreatorExecutor)
	salesSvc := salesapp.NewService(postgressales.NewRepository(pool, schema, postgressales.WithSalesOrderAssetDir(assetDir)))
	customerFulfillmentSvc.UseSalesOrderService(salesSvc)

	e.Use(supporthttp.AuthorizationMiddleware(authzSvc))

	officialaccounthttp.RegisterRoutes(e, pool, schema, customerPortalSvc, authzSvc, officialaccounthttp.ConfigFromEnv(cfg.WechatMiniAppID))
	pageentryhttp.RegisterRoutes(e, pool, schema, customerPortalSvc, authzSvc, pageentryhttp.ConfigFromEnv())
	supporthttp.RegisterRoutes(e, pool, schema, supporthttp.Dependencies{Authz: authzSvc, ERPLoginEligibility: customerFulfillmentSvc})
	sampleshttp.RegisterRoutes(e, sampleshttp.Dependencies{Service: samplesapp.NewService(samplespg.NewRepository(pool, schema)), Portal: customerPortalSvc, Authz: authzSvc, Messages: messageCenterSvc})
	messagecenterhttp.RegisterRoutes(e, messagecenterhttp.Dependencies{MessageCenter: messageCenterSvc})
	notifications := notificationhttp.RegisterRoutes(e, pool, schema, customerPortalSvc, authzSvc, salesSvc, officialaccounthttp.ConfigFromEnv(cfg.WechatMiniAppID))

	orderResolution := resolutionpg.NewRepository(pool, schema)
	customerportalhttp.RegisterRoutes(e, customerportalhttp.Dependencies{GreenBatches: greenpg.New(pool, schema), CustomerPortal: customerPortalSvc, CustomerFulfillment: customerFulfillmentSvc, Authz: authzSvc, MessageCenter: messageCenterSvc, SalesDocuments: salesSvc, EmployeeSales: salesSvc, EmployeeOrderCancellation: orderResolution, EmployeeWarehouses: stockSvc, CustomerMaintenance: customerSvc, EmployeeShareSettings: supporthttp.NewAppConfigStore(pool, schema), AssetDir: assetDir, DisableMiniPasswordLogin: cfg.DisableMiniPasswordLogin})
	freighthttp.RegisterRoutes(e, pool, schema, customerFulfillmentSvc)
	resolutionhttp.RegisterRoutes(e, orderResolution, authzSvc)
	customerfulfillmenthttp.RegisterRoutes(e, customerfulfillmenthttp.Dependencies{Authz: authzSvc, CustomerFulfillment: customerFulfillmentSvc, Customers: customerSvc, MessageCenter: messageCenterSvc, Sales: salesSvc, SharedProcessing: customerPortalSvc, AssetDir: assetDir})
	cataloghttp.RegisterRoutes(e, cataloghttp.Dependencies{Catalog: catalogSvc})
	materialshttp.RegisterRoutes(e, materialshttp.Dependencies{Materials: materialsSvc})
	bomhttp.RegisterRoutes(e, bomhttp.Dependencies{Bom: bomSvc})
	costinghttp.RegisterRoutes(e, costinghttp.Dependencies{Costing: costingSvc, Authz: authzSvc})
	inventoryhttp.RegisterRoutes(e, inventoryhttp.Dependencies{Inventory: inventorySvc})
	manufacturinghttp.RegisterRoutes(e, manufacturinghttp.Dependencies{Manufacturing: manufacturingSvc})
	stockhttp.RegisterRoutes(e, stockhttp.Dependencies{Stock: stockSvc})
	purchasehttp.RegisterRoutes(e, purchasehttp.Dependencies{Purchase: purchaseSvc})
	productionhttp.RegisterRoutes(e, productionhttp.Dependencies{Production: productionSvc, Stock: stockSvc, MessageCenter: messageCenterSvc})
	productcreatorhttp.RegisterRoutes(e, productcreatorhttp.Dependencies{Creator: productCreatorSvc, Authz: authzSvc, ProcessingPublication: productCreatorRepo, Recipes: productCreatorRepo})
	productspecmigrationhttp.RegisterRoutes(e, productspecmigrationhttp.Dependencies{Migration: productSpecMigrationSvc})
	companyhttp.RegisterRoutes(e, companyhttp.Dependencies{Company: companySvc})
	contractshttp.RegisterRoutes(e, contractshttp.Dependencies{Contracts: contractsSvc})
	customerhttp.RegisterRoutes(e, customerhttp.Dependencies{Customer: customerSvc, AssetDir: assetDir})
	saleshttp.RegisterRoutes(e, saleshttp.Dependencies{Authz: authzSvc, Sales: salesSvc, MessageCenter: messageCenterSvc, AssetDir: assetDir, CustomerScope: customerFulfillmentSvc, CustomerMall: customerPortalSvc, FulfillmentEditor: customerFulfillmentSvc})
	financehttp.RegisterRoutes(e, financehttp.Dependencies{Finance: financeSvc, CustomerAccounts: customerFulfillmentSvc})
	return func(ctx context.Context) {
		wechat := &wechataccount.WechatClient{Config: officialaccounthttp.ConfigFromEnv(cfg.WechatMiniAppID)}
		go wechat.RunFollowerSync(ctx, notifications.Repo, func(ctx context.Context, unionID string) error {
			return postgresmessagecenter.ReconcileWechatUnion(ctx, pool, schema, customerPortalSvc, wechat.Config.AppID, unionID)
		})
		notifications.Worker.Run(ctx)
	}
}

func customerPortalIdentityProvider(cfg appConfig) customerportalapp.IdentityProvider {
	if cfg.CustomerPortalDevLogin {
		return customerportalhttp.StaticIdentityProvider{
			OpenID:  cfg.CustomerPortalDevOpenID,
			UnionID: cfg.CustomerPortalDevUnionID,
		}
	}
	if cfg.WechatMiniAppID != "" && cfg.WechatMiniAppSecret != "" {
		return customerportalhttp.WechatIdentityProvider{
			AppID:     cfg.WechatMiniAppID,
			AppSecret: cfg.WechatMiniAppSecret,
		}
	}
	return customerportalhttp.DisabledIdentityProvider{}
}
