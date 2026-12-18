import { api } from './client'

export const productAPI = {
    list: (params?: any) => api.get('/public/products', { params }),
    detail: (slug: string) => api.get(`/public/products/${slug}`),
}

export const postAPI = {
    list: (params?: any) => api.get('/public/posts', { params }),
    detail: (slug: string) => api.get(`/public/posts/${slug}`),
    categories: () => api.get('/public/post-categories'),
}

export const bannerAPI = {
    list: (params?: any) => api.get('/public/banners', { params }),
}

export const categoryAPI = {
    list: (params?: any) => api.get('/public/categories', { params }),
}

export const memberLevelAPI = {
    list: () => api.get('/public/member-levels'),
}

export interface FriendLinkApplyPayload {
    name: string
    url: string
    description?: string
    contact?: string
    website_hp?: string
}

export const friendLinkAPI = {
    list: () => api.get('/public/friend-links'),
    apply: (data: FriendLinkApplyPayload) => api.post('/public/friend-links/apply', data),
}
