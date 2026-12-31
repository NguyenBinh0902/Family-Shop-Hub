import { createBrowserRouter } from 'react-router'

import { ForgotPasswordPage } from '@/features/auth/ForgotPasswordPage'
import { HomeRedirect } from '@/features/auth/HomeRedirect'
import { InvitePage } from '@/features/auth/InvitePage'
import { LoginPage } from '@/features/auth/LoginPage'
import { RegisterPage } from '@/features/auth/RegisterPage'
import { RequireAuth } from '@/features/auth/RequireAuth'
import { HouseholdsPage } from '@/features/households/HouseholdsPage'
import { InviteMemberPage } from '@/features/households/InviteMemberPage'
import { MembersPage } from '@/features/households/MembersPage'
import { EntitiesPage } from '@/features/entities/EntitiesPage'
import { EntityPage } from '@/features/entities/EntityPage'
import { NewEntityPage } from '@/features/entities/NewEntityPage'
import { OverviewPage } from '@/features/households/OverviewPage'
import { CreateStorePage } from '@/features/stores/CreateStorePage'
import { StoreHomePage } from '@/features/stores/StoreHomePage'
import { StoreSettingsPage } from '@/features/stores/StoreSettingsPage'
import { CategoriesPage } from '@/features/catalog/CategoriesPage'
import { OptionGroupFormPage, OptionGroupsPage } from '@/features/catalog/OptionGroupsPage'
import { ProductFormPage } from '@/features/catalog/ProductFormPage'
import { ProductsPage } from '@/features/catalog/ProductsPage'
import { RecipePage } from '@/features/catalog/RecipePage'
import { CountPage } from '@/features/inventory/CountPage'
import {
  CountDetailPage,
  CountsPage,
  ReceiptPage,
  ReceiptsPage,
} from '@/features/inventory/HistoryPages'
import { ReceiptFormPage } from '@/features/inventory/ReceiptFormPage'
import { StockPage } from '@/features/inventory/StockPage'
import { OrderPage, OrdersPage } from '@/features/sales/OrderPages'
import { TableOrderRoute } from '@/features/sales/TableOrderPage'
import { TablesEditPage, TablesPage } from '@/features/sales/TablesPage'
import { PosPage } from '@/features/sales/PosPage'
import { CashBookPage } from '@/features/cashbook/CashBookPage'
import { CashEntryPage } from '@/features/cashbook/CashEntryPage'
import { CollectionPage } from '@/features/customers/CollectionPage'
import { DepositPage } from '@/features/deposits/DepositPage'
import { DepositsPage } from '@/features/deposits/DepositsPage'
import { WarrantyPage } from '@/features/warranty/WarrantyPage'
import { CustomerPage } from '@/features/customers/CustomerPage'
import { CustomersPage } from '@/features/customers/CustomersPage'
import { HomePage } from '@/routes/HomePage'

import { AppLayout } from './AppLayout'

/**
 * All screens and their URLs. Store-level screens will live under
 * /stores/:storeId/... so the current store is always in the URL.
 */
export const router = createBrowserRouter([
  {
    element: <AppLayout />,
    children: [
      { index: true, element: <HomeRedirect /> },
      { path: 'login', element: <LoginPage /> },
      { path: 'register', element: <RegisterPage /> },
      { path: 'forgot-password', element: <ForgotPasswordPage /> },
      { path: 'invite', element: <InvitePage /> },
      { path: 'status', element: <HomePage /> },
      {
        element: <RequireAuth />,
        children: [
          { path: 'households', element: <HouseholdsPage /> },
          { path: 'households/:householdId/overview', element: <OverviewPage /> },
          { path: 'households/:householdId/members', element: <MembersPage /> },
          { path: 'households/:householdId/members/invite', element: <InviteMemberPage /> },
          { path: 'households/:householdId/stores/new', element: <CreateStorePage /> },
          { path: 'households/:householdId/entities', element: <EntitiesPage /> },
          { path: 'households/:householdId/entities/new', element: <NewEntityPage /> },
          { path: 'households/:householdId/entities/:entityId', element: <EntityPage /> },
          { path: 'stores/:storeId', element: <StoreHomePage /> },
          { path: 'stores/:storeId/settings', element: <StoreSettingsPage /> },
          { path: 'stores/:storeId/products', element: <ProductsPage /> },
          { path: 'stores/:storeId/products/new', element: <ProductFormPage /> },
          { path: 'stores/:storeId/products/:productId', element: <ProductFormPage /> },
          { path: 'stores/:storeId/products/:productId/recipe', element: <RecipePage /> },
          { path: 'stores/:storeId/categories', element: <CategoriesPage /> },
          { path: 'stores/:storeId/option-groups', element: <OptionGroupsPage /> },
          { path: 'stores/:storeId/option-groups/new', element: <OptionGroupFormPage /> },
          { path: 'stores/:storeId/option-groups/:groupId', element: <OptionGroupFormPage /> },
          { path: 'stores/:storeId/pos', element: <PosPage /> },
          { path: 'stores/:storeId/tables', element: <TablesPage /> },
          { path: 'stores/:storeId/tables/edit', element: <TablesEditPage /> },
          { path: 'stores/:storeId/tables/:tableId', element: <TableOrderRoute /> },
          { path: 'stores/:storeId/open-orders/:orderId', element: <TableOrderRoute /> },
          { path: 'stores/:storeId/orders', element: <OrdersPage /> },
          { path: 'stores/:storeId/orders/:orderId', element: <OrderPage /> },
          { path: 'stores/:storeId/stock', element: <StockPage /> },
          { path: 'stores/:storeId/receipts', element: <ReceiptsPage /> },
          { path: 'stores/:storeId/receipts/new', element: <ReceiptFormPage /> },
          { path: 'stores/:storeId/receipts/:receiptId', element: <ReceiptPage /> },
          { path: 'stores/:storeId/counts', element: <CountsPage /> },
          { path: 'stores/:storeId/counts/new', element: <CountPage /> },
          { path: 'stores/:storeId/counts/:countId', element: <CountDetailPage /> },
          { path: 'stores/:storeId/cashbook', element: <CashBookPage /> },
          { path: 'stores/:storeId/cashbook/:entryId', element: <CashEntryPage /> },
          { path: 'stores/:storeId/customers', element: <CustomersPage /> },
          { path: 'stores/:storeId/deposits', element: <DepositsPage /> },
          { path: 'stores/:storeId/deposits/:depositId', element: <DepositPage /> },
          { path: 'stores/:storeId/warranty', element: <WarrantyPage /> },
          { path: 'stores/:storeId/customers/:customerId', element: <CustomerPage /> },
          {
            path: 'stores/:storeId/debt-collections/:collectionId',
            element: <CollectionPage />,
          },
        ],
      },
    ],
  },
])
