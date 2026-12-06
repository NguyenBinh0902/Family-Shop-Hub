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
        ],
      },
    ],
  },
])
