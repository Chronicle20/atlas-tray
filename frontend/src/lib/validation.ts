// Frontend validation utilities that mirror backend validation logic
// This provides immediate feedback to users before submitting to backend

export interface ValidationError {
  field: string
  value: string
  message: string
  code: string
}

export interface ValidationResult {
  errors: ValidationError[]
  valid: boolean
}

export class ValidationUtils {
  /**
   * Validates installation name according to backend rules
   */
  static validateInstallationName(name: string): ValidationError[] {
    const errors: ValidationError[] = []
    const trimmedName = name.trim()

    // Check if empty
    if (!trimmedName) {
      errors.push({
        field: 'name',
        value: name,
        message: 'Installation name cannot be empty',
        code: 'EMPTY_NAME'
      })
      return errors
    }

    // Check length limits (Go uses untrimmed byte length: validation.go:107)
    if (this.byteLength(name) > 100) {
      errors.push({
        field: 'name',
        value: name,
        message: 'Installation name cannot exceed 100 characters',
        code: 'NAME_TOO_LONG'
      })
    }

    // Check for invalid characters
    const invalidChars = ['<', '>', ':', '"', '|', '?', '*', '/', '\\']
    for (const char of invalidChars) {
      if (trimmedName.includes(char)) {
        errors.push({
          field: 'name',
          value: name,
          message: `Installation name cannot contain '${char}'`,
          code: 'INVALID_CHARACTER'
        })
        break
      }
    }

    // Check for reserved names (Windows reserved names)
    const reservedNames = ['CON', 'PRN', 'AUX', 'NUL', 'COM1', 'COM2', 'COM3', 'COM4', 'COM5', 'COM6', 'COM7', 'COM8', 'COM9', 'LPT1', 'LPT2', 'LPT3', 'LPT4', 'LPT5', 'LPT6', 'LPT7', 'LPT8', 'LPT9']
    const upperName = trimmedName.toUpperCase()
    if (reservedNames.includes(upperName)) {
      errors.push({
        field: 'name',
        value: name,
        message: `Installation name cannot be a reserved name: ${upperName}`,
        code: 'RESERVED_NAME'
      })
    }

    // Check for names that are only whitespace or dots
    if (trimmedName === '' || trimmedName.replace(/[\.\s\t\n\r]/g, '') === '') {
      errors.push({
        field: 'name',
        value: name,
        message: 'Installation name cannot consist only of whitespace or dots',
        code: 'INVALID_NAME_FORMAT'
      })
    }

    return errors
  }

  /**
   * Validates executable path
   */
  static validateExecutablePath(path: string): ValidationError[] {
    const errors: ValidationError[] = []
    const trimmedPath = path.trim()

    // Check if empty
    if (!trimmedPath) {
      errors.push({
        field: 'path',
        value: path,
        message: 'Executable path cannot be empty',
        code: 'EMPTY_PATH'
      })
      return errors
    }

    // Check if path is absolute (simplified check for Windows)
    if (!this.isAbsolutePath(trimmedPath)) {
      errors.push({
        field: 'path',
        value: path,
        message: 'Executable path must be absolute',
        code: 'RELATIVE_PATH'
      })
    }

    // Note: extension validation is intentionally omitted to match the backend.
    // Go disables it (validation.go:181-196) because it should be a warning,
    // not an error. Enforcing it here would reject paths the backend accepts.

    // Check path length (Windows MAX_PATH limitation, untrimmed byte length: validation.go:199)
    if (this.byteLength(path) > 260) {
      errors.push({
        field: 'path',
        value: path,
        message: 'Path exceeds Windows MAX_PATH limit (260 characters)',
        code: 'PATH_TOO_LONG'
      })
    }

    return errors
  }

  /**
   * Validates command line arguments
   */
  static validateArguments(args: string): ValidationError[] {
    const errors: ValidationError[] = []

    // Empty args are valid
    if (!args.trim()) {
      return errors
    }

    // Check length limit (byte length, matching Go's len(): validation.go:268)
    if (this.byteLength(args) > 1000) {
      errors.push({
        field: 'args',
        value: args,
        message: 'Command line arguments cannot exceed 1000 characters',
        code: 'ARGS_TOO_LONG'
      })
    }

    // Check for balanced quotes
    if (!this.hasBalancedQuotes(args)) {
      errors.push({
        field: 'args',
        value: args,
        message: 'Command line arguments have unbalanced quotes',
        code: 'UNBALANCED_QUOTES'
      })
    }

    // Check for potentially dangerous patterns
    const dangerousPatterns = [
      'rm -rf', 'del /s', 'format', 'fdisk', 'regedit', 'net user', 'shutdown', 'restart',
      'powershell', 'cmd.exe', 'taskkill', 'wmic', 'sc delete', 'reg delete'
    ]

    const lowerArgs = args.toLowerCase()
    for (const pattern of dangerousPatterns) {
      if (lowerArgs.includes(pattern)) {
        errors.push({
          field: 'args',
          value: args,
          message: `Command line arguments contain potentially dangerous pattern: ${pattern}`,
          code: 'DANGEROUS_PATTERN'
        })
        break // Only show one dangerous pattern warning
      }
    }

    // Validate argument structure by attempting to parse (validation.go:294-297)
    if (!this.hasValidArgumentStructure(args)) {
      errors.push({
        field: 'args',
        value: args,
        message: 'Invalid argument structure: unclosed quote in arguments',
        code: 'INVALID_STRUCTURE'
      })
    }

    return errors
  }

  /**
   * Validates region name
   */
  static validateRegionName(region: string): ValidationError[] {
    const errors: ValidationError[] = []
    const trimmedRegion = region.trim()

    // Check if empty
    if (!trimmedRegion) {
      errors.push({
        field: 'region',
        value: region,
        message: 'Region name cannot be empty',
        code: 'EMPTY_REGION'
      })
      return errors
    }

    // Check length limits (Go uses untrimmed byte length: validation.go:368)
    if (this.byteLength(region) > 50) {
      errors.push({
        field: 'region',
        value: region,
        message: 'Region name cannot exceed 50 characters',
        code: 'REGION_TOO_LONG'
      })
    }

    // Check for invalid characters
    const invalidChars = ['<', '>', ':', '"', '|', '?', '*', '/', '\\']
    for (const char of invalidChars) {
      if (trimmedRegion.includes(char)) {
        errors.push({
          field: 'region',
          value: region,
          message: `Region name cannot contain '${char}'`,
          code: 'INVALID_REGION_CHARACTER'
        })
        break
      }
    }

    // Check for names that are only whitespace or dots
    if (trimmedRegion === '' || trimmedRegion.replace(/[\.\s\t\n\r]/g, '') === '') {
      errors.push({
        field: 'region',
        value: region,
        message: 'Region name cannot consist only of whitespace or dots',
        code: 'INVALID_REGION_FORMAT'
      })
    }

    return errors
  }

  /**
   * Validates an entire installation with region
   */
  static validateInstallation(installation: { name: string; path: string; args?: string }, region: string, existingNames: string[] = []): ValidationResult {
    const errors: ValidationError[] = []

    // Validate each field
    errors.push(...this.validateRegionName(region))
    errors.push(...this.validateInstallationName(installation.name))
    errors.push(...this.validateExecutablePath(installation.path))
    
    if (installation.args) {
      errors.push(...this.validateArguments(installation.args))
    }

    // Check for duplicate names
    if (existingNames.length > 0) {
      const trimmedName = installation.name.trim().toLowerCase()
      if (existingNames.some(name => name.trim().toLowerCase() === trimmedName)) {
        errors.push({
          field: 'name',
          value: installation.name,
          message: `Installation name already exists in this region`,
          code: 'DUPLICATE_NAME'
        })
      }
    }

    return {
      errors,
      valid: errors.length === 0
    }
  }

  /**
   * Validates custom icon file
   */
  static validateCustomIconFile(file: File): ValidationError[] {
    const errors: ValidationError[] = []

    // Check file type
    if (!file.type.startsWith('image/')) {
      errors.push({
        field: 'icon',
        value: file.name,
        message: 'File must be an image',
        code: 'INVALID_FILE_TYPE'
      })
      return errors
    }

    // Check supported formats
    const validTypes = ['image/png', 'image/jpeg', 'image/jpg', 'image/gif', 'image/bmp']
    if (!validTypes.includes(file.type)) {
      errors.push({
        field: 'icon',
        value: file.name,
        message: 'Image must be PNG, JPEG, GIF, or BMP format',
        code: 'UNSUPPORTED_FORMAT'
      })
    }

    // Check file size (10MB limit)
    const maxSize = 10 * 1024 * 1024 // 10MB
    if (file.size > maxSize) {
      errors.push({
        field: 'icon',
        value: file.name,
        message: 'Image file is too large (maximum 10MB)',
        code: 'FILE_TOO_LARGE'
      })
    }

    // Check if file is empty
    if (file.size === 0) {
      errors.push({
        field: 'icon',
        value: file.name,
        message: 'Image file is empty',
        code: 'EMPTY_FILE'
      })
    }

    return errors
  }

  /**
   * Sanitizes installation name
   */
  static sanitizeInstallationName(name: string): string {
    return name.trim()
      .replace(/\x00/g, '') // Remove null bytes
      .replace(/\s+/g, ' ') // Replace multiple spaces with single space
      .replace(/^[\.\s\t\n\r]+|[\.\s\t\n\r]+$/g, '') // Remove leading/trailing dots and spaces
  }

  /**
   * Sanitizes region name
   */
  static sanitizeRegionName(region: string): string {
    return region.trim()
      .replace(/\x00/g, '') // Remove null bytes
      .replace(/\s+/g, ' ') // Replace multiple spaces with single space
      .replace(/^[\.\s\t\n\r]+|[\.\s\t\n\r]+$/g, '') // Remove leading/trailing dots and spaces
  }

  /**
   * Sanitizes file path
   */
  static sanitizePath(path: string): string {
    return path.trim()
      .replace(/\x00/g, '') // Remove null bytes
  }

  /**
   * Sanitizes command line arguments
   */
  static sanitizeArguments(args: string): string {
    return args.trim()
      .replace(/\x00/g, '') // Remove null bytes
      .replace(/[\x00-\x08\x0B\x0C\x0E-\x1F\x7F]/g, '') // Remove control characters except tab and newline
  }

  // Helper methods
  private static isAbsolutePath(path: string): boolean {
    // Simple Windows absolute path check
    return /^[A-Za-z]:[\\\/]/.test(path) || path.startsWith('\\\\')
  }

  // Go's len() counts UTF-8 bytes, not UTF-16 code units, so length limits are
  // compared on the encoded byte length to stay in step with the backend.
  private static byteLength(value: string): number {
    return new TextEncoder().encode(value).length
  }

  // Mirrors validateArgumentStructure in validation.go:330-357
  private static hasValidArgumentStructure(args: string): boolean {
    let inQuotes = false
    let escapeNext = false

    for (let i = 0; i < args.length; i++) {
      if (escapeNext) {
        escapeNext = false
        continue
      }

      const char = args[i]
      if (char === '\\') {
        const next = args[i + 1]
        if (next === '"' || next === "'") {
          escapeNext = true
        }
      } else if (char === '"' || char === "'") {
        inQuotes = !inQuotes
      }
    }

    return !inQuotes
  }

  private static hasBalancedQuotes(args: string): boolean {
    let doubleQuoteCount = 0
    let singleQuoteCount = 0
    let escapeNext = false

    for (const char of args) {
      if (escapeNext) {
        escapeNext = false
        continue
      }

      switch (char) {
        case '\\':
          escapeNext = true
          break
        case '"':
          if (!escapeNext) {
            doubleQuoteCount++
          }
          break
        case "'":
          if (!escapeNext) {
            singleQuoteCount++
          }
          break
      }
    }

    return doubleQuoteCount % 2 === 0 && singleQuoteCount % 2 === 0
  }
}

// Validation hooks for React components
//
// Every method below is bound to ValidationUtils. These are static methods that
// call sibling statics through `this` (this.byteLength, this.isAbsolutePath).
// Handing out the bare function reference re-binds `this` to the returned object
// literal, where those helpers do not exist, so the first non-empty value typed
// into any field threw "this.byteLength is not a function" from inside a
// useEffect - an uncaught error that unmounts the React tree and leaves a blank
// window.
export const useValidation = () => {
  return {
    validateInstallationName: ValidationUtils.validateInstallationName.bind(ValidationUtils),
    validateExecutablePath: ValidationUtils.validateExecutablePath.bind(ValidationUtils),
    validateArguments: ValidationUtils.validateArguments.bind(ValidationUtils),
    validateRegionName: ValidationUtils.validateRegionName.bind(ValidationUtils),
    validateInstallation: ValidationUtils.validateInstallation.bind(ValidationUtils),
    validateCustomIconFile: ValidationUtils.validateCustomIconFile.bind(ValidationUtils),
    sanitizeInstallationName: ValidationUtils.sanitizeInstallationName.bind(ValidationUtils),
    sanitizeRegionName: ValidationUtils.sanitizeRegionName.bind(ValidationUtils),
    sanitizePath: ValidationUtils.sanitizePath.bind(ValidationUtils),
    sanitizeArguments: ValidationUtils.sanitizeArguments.bind(ValidationUtils)
  }
}