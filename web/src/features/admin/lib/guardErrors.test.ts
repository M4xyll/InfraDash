import type { TFunction } from 'i18next'
import { describe, expect, it } from 'vitest'

import { ApiError } from '@/api/errors'

import { classifyGuardError, describeGuardError, guardField } from './guardErrors'

const conflict = (message: string) => new ApiError(409, 'conflict', message)

describe('classifyGuardError', () => {
  it('recognises the server guards', () => {
    expect(
      classifyGuardError(
        conflict('This change would leave the instance without an active administrator'),
      ),
    ).toBe('lastAdmin')
    expect(classifyGuardError(conflict('You cannot delete your own account'))).toBe('self')
    expect(classifyGuardError(conflict('You cannot deactivate your own account'))).toBe('self')
    expect(classifyGuardError(conflict('System roles cannot be modified'))).toBe('systemRole')
    expect(classifyGuardError(conflict('The role is still assigned to 3 user(s)'))).toBe(
      'roleInUse',
    )
    expect(classifyGuardError(conflict('This email address is already in use'))).toBe('emailTaken')
    expect(classifyGuardError(conflict('This username is already taken'))).toBe('usernameTaken')
    expect(classifyGuardError(conflict('A role with this name already exists'))).toBe(
      'roleNameTaken',
    )
    expect(
      classifyGuardError(
        new ApiError(
          403,
          'forbidden',
          'This would grant or affect permissions you do not hold yourself',
        ),
      ),
    ).toBe('exceedsPermissions')
  })

  it('ignores other errors', () => {
    expect(classifyGuardError(new ApiError(403, 'forbidden', 'Forbidden'))).toBeNull()
    expect(classifyGuardError(conflict('Something else'))).toBeNull()
    expect(classifyGuardError(new ApiError(500, 'internal', 'administrator'))).toBeNull()
    expect(classifyGuardError(new Error('administrator'))).toBeNull()
  })
})

describe('describeGuardError', () => {
  const t = ((key: string) => key) as unknown as TFunction

  it('uses the admin guard messages', () => {
    expect(describeGuardError(conflict('You cannot delete your own account'), t)).toEqual({
      title: 'admin:guard.self.title',
      description: 'admin:guard.self.description',
    })
  })

  it('falls back to the generic description', () => {
    expect(describeGuardError(new ApiError(404, 'not_found', 'User not found'), t).title).toBe(
      'common:errors.codes.not_found',
    )
  })
})

describe('guardField', () => {
  it('maps conflicts to fields', () => {
    expect(guardField('emailTaken')).toBe('email')
    expect(guardField('usernameTaken')).toBe('username')
    expect(guardField('roleNameTaken')).toBe('name')
    expect(guardField('lastAdmin')).toBeNull()
    expect(guardField(null)).toBeNull()
  })
})
