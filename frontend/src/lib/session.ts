/******************************************************************************
 *  File: frontend/src/lib/session.ts
 *  Description: Frontend module for session, exporting requestServerLogout
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-29
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

export function requestServerLogout(token: string) {
  const csrfToken = localStorage.getItem('csrf_token')

  try {
    void fetch('/auth/logout', {
      method: 'POST',
      credentials: 'include',
      headers: {
        'Content-Type': 'application/json',
        Authorization: `Bearer ${token}`,
        ...(csrfToken ? { 'X-CSRF-Token': csrfToken } : {}),
      },
      body: JSON.stringify({}),
    }).catch(error => {
      console.error('Logout request failed:', error)
    })
  } catch (error) {
    console.error('Logout request failed:', error)
  }
}
