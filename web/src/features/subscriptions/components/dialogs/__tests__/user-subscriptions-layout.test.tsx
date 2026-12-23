/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { render, screen } from '@testing-library/react'
import { expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { UserSubscriptionsDialog } from '../user-subscriptions-dialog'

it('keeps the full table height inside the scrolling drawer when a user has many subscriptions', async () => {
  const subscriptions = Array.from({ length: 20 }, (_, index) => ({
    subscription: {
      id: index + 101,
      user_id: 2,
      plan_id: 1,
      status: 'active',
      start_time: 1700000000,
      end_time: 0,
      amount_total: 0,
      amount_used: 0,
    },
  }))
  vi.spyOn(api, 'get').mockImplementation(async (url) => ({
    data: {
      success: true,
      data:
        url === '/api/subscription/admin/users/2/subscriptions'
          ? subscriptions
          : [],
    },
  }))

  render(
    <UserSubscriptionsDialog open user={{ id: 2 }} onOpenChange={vi.fn()} />
  )

  const lastId = await screen.findByRole('cell', { name: '120' })
  // jsdom has no layout engine. Check the flex item that owns the table height.
  expect(lastId.closest('.overflow-y-auto > *')).toHaveClass('shrink-0')
})
