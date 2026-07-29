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
