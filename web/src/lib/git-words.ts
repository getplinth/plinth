import { driverTitle } from './drivers'

/** What a Git host calls the place an application's repositories live in. */
export function gitGroupWord(driver?: string): string {
  if (driver === 'gitlab') return 'group'
  if (driver === 'gitea' || driver === 'github') return 'organization'
  return 'group or organization'
}

/** For example "GitLab group" or "Gitea organization". */
export function inGit(driver: string): string {
  return `${driverTitle(driver)} ${gitGroupWord(driver)}`
}
