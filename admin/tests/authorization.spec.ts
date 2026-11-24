import {test, expect} from './fixtures'

test('isolated harness guest, forbidden, grant and revoke', async ({page, auth}) => {
    await page.goto('/__acceptance/categories')
    await expect(page).toHaveURL('/auth/login')
    auth.authenticated = true
    await page.goto('/__acceptance/categories')
    await expect(page.getByRole('alert')).toContainText('do not have permission')
    await expect(page.getByText('Categories menu')).toHaveCount(0)
    await expect(page.getByRole('heading', {name: 'Protected categories'})).toHaveCount(0)
    auth.permissions = ['categories.read', 'categories.manage']
    await page.getByRole('button', {name: 'Refresh permissions'}).click()
    await expect(page.getByRole('heading', {name: 'Protected categories'})).toBeVisible()
    await expect(page.getByText('Categories loaded')).toBeVisible()
    await expect(page.getByRole('button', {name: 'Create category'})).toBeVisible()
    auth.permissions = []
    await page.getByRole('button', {name: 'Refresh permissions'}).click()
    await expect(page.getByRole('alert')).toContainText('do not have permission')
    await expect(page.getByText('Categories menu')).toHaveCount(0)
    await expect(page.getByRole('button', {name: 'Create category'})).toHaveCount(0)
})
