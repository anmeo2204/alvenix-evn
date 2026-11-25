import {expect, type Page} from '@playwright/test'

/** The styled checkbox exposes its visible label as the pointer target. */
export async function setCheckbox(page: Page, name: string, checked: boolean) {
    const input = page.getByRole('checkbox', {name, exact: true})
    await expect(input).toBeEnabled()
    if ((await input.isChecked()) !== checked) await page.locator('label').filter({has: input}).click()
    await expect(input).toBeChecked({checked})
}
