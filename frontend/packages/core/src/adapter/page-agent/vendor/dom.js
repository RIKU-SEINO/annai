/**
 * annai: copied from @page-agent/page-controller 1.12.4 (src/dom/index.ts, MIT, see LICENSE).
 * @edit annai convert TypeScript to JavaScript; types are in dom.d.ts
 * @edit annai remove the global listeners that clean up highlights; annai calls cleanUpHighlights itself
 * @edit annai remove getElementTextMap, which annai does not use
 * @edit annai do not draw the numbered boxes on the user's page
 */
import domTree from './dom-tree.js'

/**
 * Viewport expansion for DOM tree extraction.
 * -1 means full page (no viewport restriction)
 * 0 means viewport only
 * positive values expand the viewport by that many pixels
 *
 * @note Since isTopElement depends on elementFromPoint,
 * it returns null when out of viewport, this feature has no practical use, only differ between -1 and 0
 */
const DEFAULT_VIEWPORT_EXPANSION = -1

export function resolveViewportExpansion(viewportExpansion) {
	return viewportExpansion ?? DEFAULT_VIEWPORT_EXPANSION
}


// TODO: corresponding roles
const SEMANTIC_TAGS = new Set([
	'nav',
	'menu',
	// 'main',
	'header',
	'footer',
	'aside',
	// 'article',
	// 'form',
	'dialog',
])

/**
 * 用于检测可交互元素是否是新出现的。
 */
const newElementsCache = new WeakMap()

export function getFlatTree(config) {
	const viewportExpansion = resolveViewportExpansion(config.viewportExpansion)

	const interactiveBlacklist = []
	for (const item of config.interactiveBlacklist || []) {
		if (typeof item === 'function') {
			interactiveBlacklist.push(item())
		} else {
			interactiveBlacklist.push(item)
		}
	}

	const interactiveWhitelist = []
	for (const item of config.interactiveWhitelist || []) {
		if (typeof item === 'function') {
			interactiveWhitelist.push(item())
		} else {
			interactiveWhitelist.push(item)
		}
	}

	/**
	 * @edit annai do not draw the numbered boxes on the user's page
	 */
	const elements = domTree({
		doHighlightElements: false,
		debugMode: true,
		focusHighlightIndex: -1,
		viewportExpansion,
		interactiveBlacklist,
		interactiveWhitelist,
		highlightOpacity: config.highlightOpacity ?? 0.0,
		highlightLabelOpacity: config.highlightLabelOpacity ?? 0.1,
	})

	const currentUrl = window.location.href

	/**
	 * 标记新出现的元素
	 * @todo browser-use 使用 hash(位置，属性等信息) 来判断是否同一个元素，
	 *       能够解决 1. 元素被删除后重新添加 2. 页面卸载 等问题。
	 *       这里先简单做.
	 */
	for (const nodeId in elements.map) {
		const node = elements.map[nodeId]
		if (node.isInteractive && node.ref) {
			const ref = node.ref
			// @note 这样太严格，元素是可以跨页面存在的
			// if (newElementsCache.get(ref) !== currentUrl) {
			if (!newElementsCache.has(ref)) {
				newElementsCache.set(ref, currentUrl)
				node.isNew = true
			}
		}
	}

	return elements
}

const globRegexCache = new Map()

function globToRegex(pattern) {
	let regex = globRegexCache.get(pattern)
	if (!regex) {
		const escaped = pattern.replace(/[.+^${}()|[\]\\]/g, '\\$&')
		regex = new RegExp(`^${escaped.replace(/\*/g, '.*')}$`)
		globRegexCache.set(pattern, regex)
	}
	return regex
}

function matchAttributes(attrs, patterns) {
	const result = {}

	for (const pattern of patterns) {
		if (pattern.includes('*')) {
			const regex = globToRegex(pattern)
			for (const key of Object.keys(attrs)) {
				if (regex.test(key) && attrs[key].trim()) {
					result[key] = attrs[key].trim()
				}
			}
		} else {
			const value = attrs[pattern]
			if (value && value.trim()) {
				result[pattern] = value.trim()
			}
		}
	}

	return result
}


/**
 * 对应 python 中的 views::clickable_elements_to_string,
 * 将 dom 信息处理成适合 llm 阅读的文本格式
 * @形如
 * ``` text
 * [0]<a aria-label=page-agent.js 首页 />
 * [1]<div >P />
 * [2]<div >page-agent.js
 * UI Agent in your webpage />
 * [3]<a >文档 />
 * [4]<a aria-label=查看源码（在新窗口打开）>源码 />
 * UI Agent in your webpage
 * 用户输入需求，AI 理解页面并自动操作。
 * [5]<a role=button>快速开始 />
 * [6]<a role=button>查看文档 />
 * 无需后端
 * ```
 * 其中可交互元素用序号标出，提示llm可以用序号操作。
 * 缩进代表父子关系。
 * 普通文本则直接列出来。
 *
 * @todo 数据脱敏过滤器
 */
export function flatTreeToString(flatTree, includeAttributes = [], keepSemanticTags = false) {
	const DEFAULT_INCLUDE_ATTRIBUTES = [
		'title',
		'type',
		'checked',
		'name',
		'role',
		'value',
		'placeholder',
		'data-date-format',
		'alt',
		'aria-label',
		'aria-expanded',
		'data-state',
		'aria-checked',

		// @edit added for better form handling
		'id',
		'for',

		// for jump check
		'target',

		// absolute position dropdown menu
		'aria-haspopup',
		'aria-controls',
		'aria-owns',

		// content editable
		'contenteditable',
	]

	const includeAttrs = [...includeAttributes, ...DEFAULT_INCLUDE_ATTRIBUTES]

	// Helper function to cap text length
	const capTextLength = (text, maxLength) => {
		if (text.length > maxLength) {
			return text.substring(0, maxLength) + '...'
		}
		return text
	}

	// Build tree structure from flat map
	const buildTreeNode = (nodeId) => {
		const node = flatTree.map[nodeId]
		if (!node) return null

		if (node.type === 'TEXT_NODE') {
			const textNode = node
			return {
				type: 'text',
				text: textNode.text,
				isVisible: textNode.isVisible,
				parent: null,
				children: [],
			}
		} else {
			const elementNode = node
			const children = []

			if (elementNode.children) {
				for (const childId of elementNode.children) {
					const child = buildTreeNode(childId)
					if (child) {
						child.parent = null // Will be set later
						children.push(child)
					}
				}
			}

			return {
				type: 'element',
				tagName: elementNode.tagName,
				attributes: elementNode.attributes ?? {},
				isVisible: elementNode.isVisible ?? false,
				isInteractive: elementNode.isInteractive ?? false,
				isTopElement: elementNode.isTopElement ?? false,
				isNew: elementNode.isNew ?? false,
				highlightIndex: elementNode.highlightIndex,
				parent: null,
				children,
				extra: elementNode.extra ?? {},
			}
		}
	}

	// Set parent references
	const setParentReferences = (node, parent = null) => {
		node.parent = parent
		for (const child of node.children) {
			setParentReferences(child, node)
		}
	}

	// Build root node
	const rootNode = buildTreeNode(flatTree.rootId)
	if (!rootNode) return ''

	setParentReferences(rootNode)

	// Helper to check if text node has parent with highlight index
	const hasParentWithHighlightIndex = (node) => {
		let current = node.parent
		while (current) {
			if (current.type === 'element' && current.highlightIndex !== undefined) {
				return true
			}
			current = current.parent
		}
		return false
	}

	// Helper to check if parent is top element
	// const isParentTopElement = (node: TreeNode): boolean => {
	// 	return node.parent?.type === 'element' && node.parent.isTopElement === true
	// }

	// Main processing function
	const processNode = (node, depth, result) => {
		let nextDepth = depth
		const depthStr = '\t'.repeat(depth)

		if (node.type === 'element') {
			const isSemantic = keepSemanticTags && node.tagName && SEMANTIC_TAGS.has(node.tagName)

			// Add element with highlight_index
			if (node.highlightIndex !== undefined) {
				nextDepth += 1

				const text = getAllTextTillNextClickableElement(node)
				let attributesHtmlStr = ''

				if (includeAttrs.length > 0 && node.attributes) {
					const attributesToInclude = matchAttributes(node.attributes, includeAttrs)

					// Remove duplicate values (for attributes longer than 5 chars)
					const keys = Object.keys(attributesToInclude)
					if (keys.length > 1) {
						const keysToRemove = new Set()
						const seenValues = {}

						for (const key of keys) {
							const value = attributesToInclude[key]
							if (value.length > 5) {
								if (value in seenValues) {
									keysToRemove.add(key)
								} else {
									seenValues[value] = key
								}
							}
						}

						for (const key of keysToRemove) {
							delete attributesToInclude[key]
						}
					}

					// Remove role if it matches tagName
					if (attributesToInclude.role === node.tagName) {
						delete attributesToInclude.role
					}

					// Remove attributes that duplicate text content
					const attrsToRemoveIfTextMatches = ['aria-label', 'placeholder', 'title']
					for (const attr of attrsToRemoveIfTextMatches) {
						if (
							attributesToInclude[attr] &&
							attributesToInclude[attr].toLowerCase().trim() === text.toLowerCase().trim()
						) {
							delete attributesToInclude[attr]
						}
					}

					if (Object.keys(attributesToInclude).length > 0) {
						attributesHtmlStr = Object.entries(attributesToInclude)
							.map(([key, value]) => `${key}=${capTextLength(value, 20)}`)
							.join(' ')
					}
				}

				// Build the line
				const highlightIndicator = node.isNew
					? `*[${node.highlightIndex}]`
					: `[${node.highlightIndex}]`
				let line = `${depthStr}${highlightIndicator}<${node.tagName ?? ''}`

				if (attributesHtmlStr) {
					line += ` ${attributesHtmlStr}`
				}

				/**
				 * @edit scrollable 数据
				 */
				if (node.extra) {
					if (node.extra.scrollable) {
						let scrollDataText = ''
						if (node.extra.scrollData?.left)
							scrollDataText += `left=${node.extra.scrollData.left}, `
						if (node.extra.scrollData?.top) scrollDataText += `top=${node.extra.scrollData.top}, `
						if (node.extra.scrollData?.right)
							scrollDataText += `right=${node.extra.scrollData.right}, `
						if (node.extra.scrollData?.bottom)
							scrollDataText += `bottom=${node.extra.scrollData.bottom}`

						line += ` data-scrollable="${scrollDataText}"`
					}
				}

				if (text) {
					const trimmedText = text.trim()
					if (!attributesHtmlStr) {
						line += ' '
					}
					line += `>${trimmedText}`
				} else if (!attributesHtmlStr) {
					line += ' '
				}

				line += ' />'
				result.push(line)
			}

			// special treatment for semantic tags
			// even if they are not interactive, we can keep them for clear context

			const emitSemantic = isSemantic && node.highlightIndex === undefined
			// to check if this tag is empty
			const mark = emitSemantic ? result.length : -1

			if (emitSemantic) {
				result.push(`${depthStr}<${node.tagName}>`)
				nextDepth += 1
			}

			for (const child of node.children) {
				processNode(child, nextDepth, result)
			}

			if (emitSemantic) {
				// empty tag should be removed
				if (result.length === mark + 1) {
					result.pop()
				} else {
					result.push(`${depthStr}</${node.tagName}>`)
				}
			}
		} else if (node.type === 'text') {
			// Add text only if it doesn't have a highlighted parent
			if (hasParentWithHighlightIndex(node)) {
				return
			}

			if (
				node.parent &&
				node.parent.type === 'element' &&
				node.parent.isVisible &&
				node.parent.isTopElement
			) {
				result.push(`${depthStr}${node.text ?? ''}`)
			}
		}
	}

	const result = []
	processNode(rootNode, 0, result)
	return result.join('\n')
}

// Get all text until next clickable element
export const getAllTextTillNextClickableElement = (node, maxDepth = -1) => {
	const textParts = []

	const collectText = (currentNode, currentDepth) => {
		if (maxDepth !== -1 && currentDepth > maxDepth) {
			return
		}

		// Skip this branch if we hit a highlighted element (except for the current node)
		if (
			currentNode.type === 'element' &&
			currentNode !== node &&
			currentNode.highlightIndex !== undefined
		) {
			return
		}

		if (currentNode.type === 'text' && currentNode.text) {
			textParts.push(currentNode.text)
		} else if (currentNode.type === 'element') {
			for (const child of currentNode.children) {
				collectText(child, currentDepth + 1)
			}
		}
	}

	collectText(node, 0)
	return textParts.join('\n').trim()
}

export function getSelectorMap(flatTree) {
	const selectorMap = new Map()

	const keys = Object.keys(flatTree.map)
	for (const key of keys) {
		const node = flatTree.map[key]
		if (node.isInteractive && typeof node.highlightIndex === 'number') {
			selectorMap.set(node.highlightIndex, node)
		}
	}

	return selectorMap
}

export function cleanUpHighlights() {
	const cleanupFunctions = window._highlightCleanupFunctions || []
	for (const cleanup of cleanupFunctions) {
		if (typeof cleanup === 'function') {
			cleanup()
		}
	}

	;window._highlightCleanupFunctions = []
}

