import { fireEvent, render, screen } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import type { ComponentProps } from 'react'
import { describe, expect, it } from 'vitest'
import { ConditionsStep } from '../pelletWizard/ConditionsStep'

const values: ComponentProps<typeof ConditionsStep>['values'] = {
  distanceValue: '', distanceUnit: 'meters', savedLocationId: null, location: { label: '' }, windMph: '',
  tempCelsius: '', humidityPct: '', notes: '', velocityFps: '', velocitySd: '', extremeSpreadFps: '',
  benchSetup: '', scopeDetails: '', barometricPressure: '',
}

describe('ConditionsStep', () => {
  it('names every field from its label and says when a section is open', () => {
    render(
      <QueryClientProvider client={new QueryClient()}>
        <ConditionsStep values={values} onChange={() => {}} />
      </QueryClientProvider>,
    )

    for (const name of ['Chronograph', 'Advanced']) {
      const toggle = screen.getByRole('button', { name })
      expect(toggle.getAttribute('aria-expanded')).toBe('false')
      fireEvent.click(toggle)
      expect(toggle.getAttribute('aria-expanded')).toBe('true')
    }

    for (const name of [
      'Distance', 'Unit', 'Wind (mph)', 'Temp (°C)', 'Humidity (%)', 'Notes', 'Vel. (fps)', 'SD', 'ES (fps)',
      'Bench / rest setup', 'Scope details', 'Pressure (mbar)',
    ]) {
      expect(screen.getByLabelText(name)).toBeTruthy()
    }
  })
})
